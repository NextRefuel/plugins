package report

import "testing"

func TestCleanWindowsDropsOnlyTheBadOne(t *testing.T) {
	good, bad, neg := 40.0, 150.0, -1.0
	in := []Window{
		{Key: "five_hour", Percent: &good, WindowS: 18000},
		{Key: "weekly", Percent: &bad, WindowS: 604800},
		{Key: "five_hour", Percent: &good, WindowS: 18000},
		{Key: "Chave Ruim", Percent: &good},
		{Key: "opus", Percent: &neg},
		{Key: "sonnet", Percent: &good},
	}
	kept, dropped := CleanWindows(in)
	if len(kept) != 2 || kept[0].Key != "five_hour" || kept[1].Key != "sonnet" {
		t.Fatalf("ficaram %+v", kept)
	}
	if len(dropped) != 4 {
		t.Fatalf("saíram %v", dropped)
	}
}
