package main

import (
	"financialExchange/enum"
	"financialExchange/modifiers"
	"financialExchange/storage"
	"fmt"
	"log/slog"
	"os"
	"time"

	"uuid"
)

func main() {
	options := slog.HandlerOptions{
		Level: slog.LevelInfo,
	}
	handler := slog.NewJSONHandler(os.Stdout, &options)
	logger := slog.New(handler)

	orderBook := storage.NewStore[uuid.UUID, enum.Order](10)

	uuidOrder1 := uuid.NewV7()
	uuidOrder2 := uuid.NewV7()

	now := time.Now().UTC()

	orderBuy := enum.Order{
		ID:        uuidOrder1,
		TraderID:  uuid.NewV4(),
		Side:      enum.SideBuy,
		Type:      enum.OrderTypeLimit,
		Symbo:     "USD",
		Price:     1000.00,
		Quantity:  2.00,
		Filled:    0.00,
		Status:    enum.OrderStatusNew,
		CreatedAt: now,
		UpdatedAt: now,
	}

	orderSell := enum.Order{
		ID:        uuidOrder2,
		TraderID:  uuid.NewV4(),
		Side:      enum.SideSell,
		Type:      enum.OrderTypeLimit,
		Symbo:     "USD",
		Price:     1000.00,
		Quantity:  1.00,
		Filled:    0.00,
		Status:    enum.OrderStatusNew,
		CreatedAt: now,
		UpdatedAt: now,
	}

	fmt.Scanln()

	logger.Info("Заявки созданы", "buy_order", orderBuy, "sell_order", orderSell)
	orderBook.Put(uuidOrder1, orderBuy)
	orderBook.Put(uuidOrder2, orderSell)

	fmt.Scanln()

	trade, ok := matchOrders(orderBook, orderBuy.ID, orderSell.ID, logger)
	if ok {
		logger.Info("Сделка создана", slog.Any("trade", trade))
	} else {
		logger.Warn("Сделка не была совершена")
	}

	fmt.Scanln()
}

// функция сводит заявку на покупку и заявку на продажу, если их условия совпадают
func matchOrders(storage *storage.Store[uuid.UUID, enum.Order], buyID, sellID uuid.UUID, logger *slog.Logger) (enum.Trade, bool) {
	var zeroTrade enum.Trade

	// Получаем обе заявки из хранилища по их ID
	buyOrder, buyOk := storage.Get(buyID)
	sellOrder, sellOk := storage.Get(sellID)

	if !buyOk || !sellOk {
		logger.Error("Возникли ошибки с поиском заказов в хранилище")
		return zeroTrade, false
	}

	// Проверяем, что торговая пара в обеих заявках одинаковая
	if buyOrder.Symbo != sellOrder.Symbo {
		logger.Warn("Сделка не может быть осуществлена в связи несовпадением валют")
		return zeroTrade, false
	}

	// Убеждаемся, что ни одна из заявок ещё не исполнена полностью
	if buyOrder.Status == enum.OrderStatusFilled || sellOrder.Status == enum.OrderStatusFilled {
		logger.Warn("Заказы уже завершены")
		return zeroTrade, false
	}

	// Цена покупателя должна быть не ниже цены продавца
	if buyOrder.Price < sellOrder.Price {
		logger.Info("Сделка не может быть совершена из-за несовпадения цен")
		return zeroTrade, false
	}

	// Вычисляем объём сделки по минимальному остатку из двух заявок
	quantityTrade := min(buyOrder.Remaining(), sellOrder.Remaining())

	// Списываем объём сделки из заявки на покупку
	updatedBuyOrder, ok := storage.Update(buyID, modifiers.ModifierForOrder(quantityTrade))
	if !ok {
		logger.Error("Произошла ошибка при обновлении buyOrder")
		return zeroTrade, false
	}

	// Списываем объём сделки из заявки на продажу
	updatedSellOrder, ok := storage.Update(sellID, modifiers.ModifierForOrder(quantityTrade))
	if !ok {
		logger.Error("Произошла ошибка при обновлении sellOrder")
		return zeroTrade, false
	}

	logger.Info("Заявки обновлены", "buy_order", updatedBuyOrder, "sell_order", updatedSellOrder)

	// Формируем структуру сделки
	trade := enum.Trade{
		ID:          uuid.NewV7(),
		Symbol:      updatedBuyOrder.Symbo,
		BuyOrderID:  updatedBuyOrder.ID,
		SellOrderID: updatedSellOrder.ID,
		BuyerID:     updatedBuyOrder.TraderID,
		SellerID:    updatedSellOrder.TraderID,
		Price:       enum.RoundPrice(sellOrder.Price),
		Quantity:    quantityTrade,
		ExecutedAt:  time.Now().UTC(),
	}

	// Фиксируем итоговый результат успешной сделки в логах
	logger.Info("Сделка успешно проведена",
		slog.String("trade_id", trade.ID.String()),
		slog.Float64("quantity", trade.Quantity),
		slog.Float64("price", trade.Price),
		slog.Any("buy_order", updatedBuyOrder),
		slog.Any("sell_order", updatedSellOrder),
	)

	return trade, true
}
