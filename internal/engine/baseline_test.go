package engine

import "testing"

func TestMedian(t *testing.T) {
	if got := Median([]float64{1, 3, 2}); got != 2 {
		t.Fatalf("got %v", got)
	}
	if got := Median([]float64{1, 2, 3, 4}); got != 2.5 {
		t.Fatalf("got %v", got)
	}
}

func TestEvaluateDrift(t *testing.T) {
	d := EvaluateDrift(110, 100, 5, 0.5)
	if !d.Triggered || d.DeltaPct < 9.9 {
		t.Fatalf("%+v", d)
	}
	d = EvaluateDrift(102, 100, 5, 0.5)
	if d.Triggered {
		t.Fatalf("should not trigger: %+v", d)
	}
}

func TestFingerprint(t *testing.T) {
	a := Fingerprint("Mąka Tortowa 25kg", "worek", "")
	b := Fingerprint("maka tortowa 25kg", "WOREK", "")
	if a != b {
		t.Fatalf("%q vs %q", a, b)
	}
	if Fingerprint("x", "szt", "5901") != "ean:5901" {
		t.Fatal("ean preferred")
	}
}
