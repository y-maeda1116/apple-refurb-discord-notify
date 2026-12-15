package main

import (
	"testing"

	"pgregory.net/rapid"
)

// 別途の検証で確かめた「新着・再入庫の判定」の性質を、実装に対してランダムな入力で確かめる。
// モデル（素朴な再実装）との差分テストと、性質そのもののテストの両方を書く。

// 在庫の状態: 無い / 在庫あり / 在庫切れ
const (
	stAbsent = iota
	stIn
	stOut
)

// 商品の候補。名前・RAM・価格のうち 1 つだけ違うもの（価格違いは別 ID になる）を含める。
var pbtPool = []NormalizedProduct{
	{Name: "Mac mini M4", RAM: "24GB", RAMGB: 24, Price: "¥100,000", PriceRaw: 100000},
	{Name: "Mac mini M4", RAM: "24GB", RAMGB: 24, Price: "¥99,000", PriceRaw: 99000},
	{Name: "Mac mini M4", RAM: "32GB", RAMGB: 32, Price: "¥100,000", PriceRaw: 100000},
	{Name: "Mac mini M4 Pro", RAM: "24GB", RAMGB: 24, Price: "¥100,000", PriceRaw: 100000},
	{Name: "Mac mini M4 Pro", RAM: "48GB", RAMGB: 48, Price: "¥250,000", PriceRaw: 250000},
	{Name: "", RAM: "", RAMGB: 0, Price: "", PriceRaw: 0},
}

func pbtID(i int) string { return generateUniqueID(pbtPool[i]) }

type pbtCase struct {
	cur   []int        // 取得した一覧（pool の添字。空・重複あり）
	state map[int]int  // 初期の在庫状態（pool の添字 -> st*）
	ok    map[int]bool // 通知の成否（ID ごとに決まる）
}

func genPBTCase(t *rapid.T) pbtCase {
	n := len(pbtPool)
	// 空・1 件・重複だらけの一覧に当たりやすくする
	cur := rapid.OneOf(
		rapid.Just([]int(nil)),
		rapid.SliceOfN(rapid.IntRange(0, n-1), 1, 1),
		rapid.SliceOfN(rapid.IntRange(0, 1), 0, 8),
		rapid.SliceOfN(rapid.IntRange(0, n-1), 0, 12),
	).Draw(t, "cur")
	c := pbtCase{cur: cur, state: map[int]int{}, ok: map[int]bool{}}
	for i := 0; i < n; i++ {
		c.state[i] = rapid.IntRange(stAbsent, stOut).Draw(t, "state")
		c.ok[i] = rapid.Bool().Draw(t, "ok")
	}
	return c
}

func (c pbtCase) inventory() *Inventory {
	inv := &Inventory{Products: map[string]ProductInfo{}}
	for i, s := range c.state {
		switch s {
		case stIn:
			inv.Products[pbtID(i)] = ProductInfo{Name: pbtPool[i].Name, InStock: true}
		case stOut:
			inv.Products[pbtID(i)] = ProductInfo{Name: pbtPool[i].Name, InStock: false}
		}
	}
	return inv
}

type pbtCall struct {
	idx    int
	status string
}

// 実装を呼び、notify の呼び出し順と通知成功の件数を記録する。
func runImpl(inv *Inventory, cur []int, ok func(int) bool) (calls []pbtCall, notified []int, n int) {
	var products []NormalizedProduct
	byID := map[string]int{}
	for i := range pbtPool {
		byID[pbtID(i)] = i
	}
	for _, i := range cur {
		products = append(products, pbtPool[i])
	}
	n = processInventory(inv, products, func(p NormalizedProduct, status string) bool {
		i := byID[generateUniqueID(p)]
		calls = append(calls, pbtCall{i, status})
		r := ok(i)
		if r {
			notified = append(notified, i)
		}
		return r
	})
	return
}

// モデル: ID -> 状態の写像に対する scan と markOut。
func modelRun(state map[int]int, cur []int, ok func(int) bool) (calls []pbtCall, notified []int, out map[int]int) {
	out = map[int]int{}
	for k, v := range state {
		out[k] = v
	}
	for _, k := range cur {
		if out[k] == stIn {
			continue
		}
		status := "new"
		if out[k] == stOut {
			status = "reinstated"
		}
		calls = append(calls, pbtCall{k, status})
		if ok(k) {
			notified = append(notified, k)
			out[k] = stIn
		}
	}
	inCur := map[int]bool{}
	for _, k := range cur {
		inCur[k] = true
	}
	for k, v := range out {
		if !inCur[k] && v == stIn {
			out[k] = stOut
		}
	}
	return
}

func stateOf(inv *Inventory, i int) int {
	info, ok := inv.Products[pbtID(i)]
	switch {
	case !ok:
		return stAbsent
	case info.InStock:
		return stIn
	default:
		return stOut
	}
}

func TestPBTIDsDistinctPerProduct(t *testing.T) {
	// 価格・RAM・名前のどれが違っても別 ID（価格違いは新着扱いになる設計）
	seen := map[string]int{}
	for i := range pbtPool {
		id := pbtID(i)
		if j, dup := seen[id]; dup {
			t.Fatalf("pool %d と %d の ID が衝突: %s", j, i, id)
		}
		seen[id] = i
	}
}

// 実装がモデルと一致する（通知の順序・ステータス・件数・最終的な在庫状態）。
func TestPBTProcessInventoryMatchesModel(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := genPBTCase(t)
		ok := func(i int) bool { return c.ok[i] }
		inv := c.inventory()
		calls, notified, n := runImpl(inv, c.cur, ok)
		mcalls, mnotified, mstate := modelRun(c.state, c.cur, ok)

		if n != len(notified) || len(notified) != len(mnotified) {
			t.Fatalf("通知件数 impl=%d(返り値 %d) model=%d", len(notified), n, len(mnotified))
		}
		if len(calls) != len(mcalls) {
			t.Fatalf("notify 呼び出し impl=%v model=%v", calls, mcalls)
		}
		for i := range calls {
			if calls[i] != mcalls[i] {
				t.Fatalf("notify 呼び出し %d 番目 impl=%v model=%v", i, calls[i], mcalls[i])
			}
		}
		for i := range pbtPool {
			if got := stateOf(inv, i); got != mstate[i] {
				t.Fatalf("商品 %d の在庫状態 impl=%d model=%d", i, got, mstate[i])
			}
		}
	})
}

// 1 回の実行で同じ ID を 2 回通知しない／通知したのは一覧にあり、在庫ありでなかったもので、成功したものだけ。
func TestPBTNotifiedOnlyNewOrRestockedAndNoDup(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := genPBTCase(t)
		ok := func(i int) bool { return c.ok[i] }
		inv := c.inventory()
		_, notified, _ := runImpl(inv, c.cur, ok)
		inCur := map[int]bool{}
		for _, k := range c.cur {
			inCur[k] = true
		}
		seen := map[int]bool{}
		for _, k := range notified {
			if seen[k] {
				t.Fatalf("商品 %d を 2 回通知した", k)
			}
			seen[k] = true
			if !inCur[k] || c.state[k] == stIn || !ok(k) {
				t.Fatalf("通知してはいけない商品 %d を通知した (in 一覧=%v 初期=%d ok=%v)", k, inCur[k], c.state[k], ok(k))
			}
			if stateOf(inv, k) != stIn {
				t.Fatalf("通知した商品 %d が在庫ありになっていない", k)
			}
		}
		// 一覧にあって、在庫ありでなく、通知に成功できるものは必ず通知される
		for k := range inCur {
			if c.state[k] != stIn && ok(k) && !seen[k] {
				t.Fatalf("通知すべき商品 %d を通知しなかった", k)
			}
		}
	})
}

// 通知に失敗したものは在庫ありにしない（次回また試す）。在庫ありだったものは一覧にある限り在庫ありのまま。
func TestPBTFailedNotifyKeptAndInStockStays(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := genPBTCase(t)
		ok := func(i int) bool { return c.ok[i] }
		inv := c.inventory()
		runImpl(inv, c.cur, ok)
		inCur := map[int]bool{}
		for _, k := range c.cur {
			inCur[k] = true
		}
		for k := range pbtPool {
			got := stateOf(inv, k)
			switch {
			case inCur[k] && c.state[k] != stIn && !ok(k):
				if got != c.state[k] {
					t.Fatalf("通知失敗の商品 %d の状態が変わった %d -> %d", k, c.state[k], got)
				}
			case inCur[k] && c.state[k] == stIn:
				if got != stIn {
					t.Fatalf("一覧にある在庫あり商品 %d が在庫ありでなくなった", k)
				}
			case !inCur[k] && c.state[k] == stIn:
				if got != stOut {
					t.Fatalf("一覧から消えた商品 %d が在庫切れになっていない", k)
				}
			case !inCur[k]:
				if got != c.state[k] {
					t.Fatalf("一覧に無い商品 %d の状態が変わった %d -> %d", k, c.state[k], got)
				}
			}
		}
	})
}

// 全部の通知に成功した後、同じ一覧でもう一度実行しても何も通知しない。
func TestPBTRerunSilentAfterAllSucceed(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := genPBTCase(t)
		allOK := func(int) bool { return true }
		inv := c.inventory()
		runImpl(inv, c.cur, allOK)
		calls, _, n := runImpl(inv, c.cur, allOK)
		if n != 0 || len(calls) != 0 {
			t.Fatalf("2 回目の実行で通知した: n=%d calls=%v", n, calls)
		}
	})
}
