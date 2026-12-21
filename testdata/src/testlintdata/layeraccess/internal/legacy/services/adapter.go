package services

import "testlintdata/layeraccess/internal/workflows/orders"

func update(w *orders.Update) error { return w.Service.Update() }
