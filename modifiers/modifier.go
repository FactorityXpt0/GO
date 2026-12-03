package modifiers

import (
	"financialExchange/enum"
	"time"
)

// функция обертки которая необходима для анонимной функции в качестве аргумента
func ModifierForOrder(sellerQuantity float64) func(enum.Order) enum.Order {
	return func(order enum.Order) enum.Order {
		order.Filled += sellerQuantity

		if order.Filled >= order.Quantity {
			order.Status = enum.OrderStatusFilled
		} else {
			order.Status = enum.OrderStatusPartiallyFilled
		}
		return order
	}
}

// обновляет объем и статус сразу для двух заявок
func Mutate(quantity float64) func(sell, buy *enum.Order) error {
	return func(sell, buy *enum.Order) error {
		now := time.Now().UTC()

		// Обновляем покупку
		buy.Filled += quantity
		buy.UpdatedAt = now
		if buy.Filled >= buy.Quantity-1e-9 {
			buy.Status = enum.OrderStatusFilled
		} else {
			buy.Status = enum.OrderStatusPartiallyFilled
		}

		// Обновляем продажу
		sell.Filled += quantity
		sell.UpdatedAt = now
		if sell.Filled >= sell.Quantity-1e-9 {
			sell.Status = enum.OrderStatusFilled
		} else {
			sell.Status = enum.OrderStatusPartiallyFilled
		}

		return nil
	}
}
