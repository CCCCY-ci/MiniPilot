package snapshot

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	nodes, err := Parse(`<view><button id="ok" disabled="true"><text> 确认 </text></button><input placeholder="姓名"/><view hidden="true"><text>hidden</text></view></view>`)
	if err != nil || len(nodes) != 6 || nodes[1].Label != "确认" || !nodes[1].Disabled || nodes[1].Selector != "#ok" || nodes[3].Label != "姓名" || !nodes[5].Hidden {
		t.Fatal(nodes, err)
	}
}
func TestBounds(t *testing.T) {
	for _, s := range []string{"", strings.Repeat("<view/>", MaxNodes+1), strings.Repeat("<view>", 150), strings.Repeat("x", 2<<20+1)} {
		if _, err := Parse(s); err == nil {
			t.Error("accepted invalid input")
		}
	}
}

func TestNestedButtonTitle(t *testing.T) {
	nodes, err := Parse(`<button> <text hidden="true">隐藏</text><view><view><text>商品甲</text></view><text>城市</text></view></button><button aria-label="商品乙"><view><text>别名</text></view></button>`)
	if err != nil || nodes[0].Label != "商品甲" || nodes[6].Label != "商品乙" {
		t.Fatal(nodes, err)
	}
}
func BenchmarkTree(b *testing.B) {
	s := strings.Repeat(`<view><button id="ok">Confirm</button></view>`, 100)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Parse(s); err != nil {
			b.Fatal(err)
		}
	}
}
