package storage

import (
	"errors"
	"financialExchange/enum"
	"log/slog"
	"sync"
	"time"
	"uuid"
)

// sync.Mutex полностью блокирует доступ и для чтения и для записи.
// RWMutex позволяет потокам читать данные одновременно, но запись осуществляется только одним потоком
var (
	ErrSameKey  = errors.New("ключи для пары совпадают")
	ErrNotFound = errors.New("ключ не найден")
)

type Store[K comparable, V any] struct {
	mutex sync.RWMutex
	items map[K]V
}

func NewStore[K comparable, V any](capacity int) *Store[K, V] {
	return &Store[K, V]{
		items: make(map[K]V, capacity),
	}
}

func convertToOrder(Value any) enum.Order {
	return Value.(enum.Order)
} //из any в (enum.Order)

func (store *Store[K, V]) Put(key K, value V) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.items[key] = value
}

func (store *Store[K, V]) Get(key K) (V, bool) {
	store.mutex.RLock()
	defer store.mutex.RUnlock()

	value, ok := store.items[key]
	return value, ok
}

func (store *Store[K, V]) Delete(key K) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if _, ok := store.items[key]; !ok {
		return false
	}

	delete(store.items, key)
	return true
}

func (store *Store[K, V]) Update(key K, modif func(V) V) (V, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	value, ok := store.items[key]
	if !ok {
		var zero V
		return zero, errors.New("儲存中未找到該鍵")
	}

	UpdatedValue := modif(value)
	store.items[key] = UpdatedValue

	return UpdatedValue, nil
}

func (store *Store[K, V]) UpdatePair(keySell, keyBuy K, mutate func(valueSell, valueBuy *V) error) error {

	//Нельзя обновлять один и тот же ключ дважды
	if keySell == keyBuy {
		return ErrSameKey
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	// Получаем значения по обоим ключам
	valueSell, okSell := store.items[keySell]
	valueBuy, okBuy := store.items[keyBuy]
	if !okSell || !okBuy {
		return ErrNotFound
	}

	// Мутируем копии: если mutate вернет ошибку, в store ничего не изменится
	if err := mutate(&valueSell, &valueBuy); err != nil {
		return err
	}

	// Фиксируем обновленные значения в хранилище
	store.items[keySell] = valueSell
	store.items[keyBuy] = valueBuy

	return nil
}

func (store *Store[K, V]) All() []V {
	store.mutex.RLock()
	defer store.mutex.RUnlock()

	out := make([]V, 0, len(store.items))
	for _, v := range store.items {
		out = append(out, v)
	}
	return out
}

type IndexedStorage[K comparable, V any] struct {
	mutex sync.RWMutex
	order []K
	byKey map[K]int //Позволяет за О(1) узнать порядок ключа в срезе
	data  map[K]V   //Хранилище значений по ключу
}

func NewIndexedStorage[K comparable, V any](capacity int) *IndexedStorage[K, V] {
	return &IndexedStorage[K, V]{
		order: make([]K, 0, capacity),
		byKey: make(map[K]int, capacity),
		data:  make(map[K]V, capacity),
	}
}

func (storage *IndexedStorage[K, V]) Put(key K, newValue V) {
	storage.mutex.Lock()
	defer storage.mutex.Unlock()

	if _, ok := storage.byKey[key]; ok {
		storage.data[key] = newValue
		// fmt.Println("Значение изменено с".value."на")
		return
	}
	storage.byKey[key] = len(storage.order)
	storage.order = append(storage.order, key)
	storage.data[key] = newValue
}

func (storage *IndexedStorage[K, V]) Delete(key K) bool {
	storage.mutex.Lock()
	defer storage.mutex.Unlock()

	indexInSlice, ok := storage.byKey[key]
	if !ok {
		return false
	}
	lastIndex := len(storage.order) - 1

	if indexInSlice != lastIndex {
		lastIndex := storage.order[lastIndex]   //Получает последний элемент среза order
		storage.order[indexInSlice] = lastIndex //Заменяет удаляемый элемент на последний элемент среза order
		storage.byKey[lastIndex] = indexInSlice //Обновляет индекс последнего элемента в мапе byKey
	}

	storage.order = storage.order[:lastIndex] //Удаляет последний элемент из среза order
	delete(storage.byKey, key)                //Удаляет ключ из мапы byKey
	delete(storage.data, key)                 //Удаляет ключ из мапы data

	return true
}

func (indexStore *IndexedStorage[K, V]) Ordered() []V {
	indexStore.mutex.RLock()
	defer indexStore.mutex.RUnlock()

	out := make([]V, len(indexStore.order))
	for index, value := range indexStore.order {
		out[index] = indexStore.data[value]
	}
	return out
}

type Storage[T comparable] struct {
	storage map[T]struct{}
} //хранение универсальных множеств

func NewStorage[T comparable](capacity int) *Storage[T] {
	return &Storage[T]{
		storage: make(map[T]struct{}, capacity),
	}
}

func (s *Storage[T]) Add(item T) {
	s.storage[item] = struct{}{}
}

func (s *Storage[T]) Set(value T) {
	s.storage[value] = struct{}{}
}

func (s *Storage[T]) Remove(value T) {
	delete(s.storage, value)
}

func (s *Storage[T]) Has(value T) bool {
	_, ok := s.storage[value]
	return ok
}

func (s *Storage[T]) Length() int {
	return len(s.storage)
}

func (s *Storage[T]) Items() []T {
	outSlice := make([]T, 0, len(s.storage))
	for value := range s.storage {
		outSlice = append(outSlice, value)
	}
	return outSlice
}

func ProcessSellOrder(sellOrder enum.Order, book *IndexedStorage[uuid.UUID, enum.Order], logger *slog.Logger) enum.Order {
	if !sellOrder.IsActive() {
		return sellOrder
	}

	for _, buyOrder := range book.Ordered() {
		if !buyOrder.IsActive() || buyOrder.Side != enum.SideBuy || buyOrder.Symbo != sellOrder.Symbo {
			continue
		}
		if buyOrder.Price < sellOrder.Price {
			continue
		}

		quantity := buyOrder.Remaining()
		if sellOrder.Remaining() < quantity {
			quantity = sellOrder.Remaining()
		}

		// Обновляем ордер на покупку
		buyOrder.Filled += quantity
		if buyOrder.Remaining() == 0 {
			buyOrder.Status = enum.OrderStatusFilled
		} else {
			buyOrder.Status = enum.OrderStatusPartiallyFilled
		}
		buyOrder.UpdatedAt = time.Now().UTC()
		book.Put(buyOrder.ID, buyOrder)
		// enum.LogOrderState(buyOrder, logger) // Логируем новое состояние ордера на покупку

		// Обновляем ордер на продажу
		sellOrder.Filled += quantity
		if sellOrder.Remaining() == 0 {
			sellOrder.Status = enum.OrderStatusFilled
		} else {
			sellOrder.Status = enum.OrderStatusPartiallyFilled
		}
		sellOrder.UpdatedAt = time.Now().UTC()
		// enum.LogOrderState(sellOrder, logger) // Логируем новое состояние ордера на продажу

		if sellOrder.Remaining() == 0 {
			break
		}
	}
	return sellOrder
}
