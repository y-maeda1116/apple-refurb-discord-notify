package main

import "testing"

func TestProcessInventoryRestockAfterEmpty(t *testing.T) {
	product := NormalizedProduct{Name: "Mac mini M4", RAMGB: 24, RAM: "24GB", Price: "¥100,000", PriceRaw: 100000}
	id := generateUniqueID(product)
	inventory := &Inventory{Products: map[string]ProductInfo{}}

	var statuses []string
	notify := func(p NormalizedProduct, status string) bool {
		statuses = append(statuses, status)
		return true
	}

	// 1. 初回: 新規として通知され in_stock になる
	if n := processInventory(inventory, []NormalizedProduct{product}, notify); n != 1 {
		t.Fatalf("初回の通知件数 = %d, want 1", n)
	}
	if !inventory.Products[id].InStock {
		t.Fatal("初回後に in_stock が true になっていない")
	}

	// 2. 0件: 通知はなく、在庫切れにマークされる
	if n := processInventory(inventory, nil, notify); n != 0 {
		t.Fatalf("0件時の通知件数 = %d, want 0", n)
	}
	if inventory.Products[id].InStock {
		t.Fatal("0件の実行後も in_stock が true のまま")
	}

	// 3. 再入庫: reinstated として通知される
	if n := processInventory(inventory, []NormalizedProduct{product}, notify); n != 1 {
		t.Fatalf("再入庫時の通知件数 = %d, want 1", n)
	}
	if !inventory.Products[id].InStock {
		t.Fatal("再入庫後に in_stock が true になっていない")
	}
	want := []string{"new", "reinstated"}
	if len(statuses) != len(want) || statuses[0] != want[0] || statuses[1] != want[1] {
		t.Fatalf("通知ステータス = %v, want %v", statuses, want)
	}
}

func TestProcessInventoryStillInStockNoNotify(t *testing.T) {
	product := NormalizedProduct{Name: "Mac mini M4", RAMGB: 24, Price: "¥100,000", PriceRaw: 100000}
	inventory := &Inventory{Products: map[string]ProductInfo{
		generateUniqueID(product): {Name: product.Name, InStock: true},
	}}
	notify := func(NormalizedProduct, string) bool {
		t.Fatal("在庫ありの商品で通知が呼ばれた")
		return false
	}
	if n := processInventory(inventory, []NormalizedProduct{product}, notify); n != 0 {
		t.Fatalf("通知件数 = %d, want 0", n)
	}
}

func TestProcessInventoryFailedNotifyKeepsRestockPending(t *testing.T) {
	product := NormalizedProduct{Name: "Mac mini M4", RAMGB: 24, Price: "¥100,000", PriceRaw: 100000}
	id := generateUniqueID(product)
	inventory := &Inventory{Products: map[string]ProductInfo{id: {Name: product.Name, InStock: false}}}
	if n := processInventory(inventory, []NormalizedProduct{product}, func(NormalizedProduct, string) bool { return false }); n != 0 {
		t.Fatalf("通知件数 = %d, want 0", n)
	}
	if inventory.Products[id].InStock {
		t.Fatal("通知失敗時に in_stock が true になった（次回再通知できなくなる）")
	}
}
