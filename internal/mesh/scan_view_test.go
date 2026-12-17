package mesh

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestScanViewRecords(t *testing.T) {
	a := testFace{{}, {4}, {0, 4}}
	b := testFace{{1, 1, -1}, {1, 1, 1}, {1, 2, 1}}
	data := asciiFixture([]testFace{{}, a, {a[2], a[1], a[0]}, {}, b})
	got, drawable, _, err := ScanView(t.Context(), data, false)
	if err != nil || !reflect.DeepEqual(got.Examples, [][2]int{{1, 4}}) ||
		!reflect.DeepEqual(drawable, [][2]int{{0, 2}}) {
		t.Fatalf("scan: %+v, drawable: %v, error: %v", got, drawable, err)
	}
	if _, empty, _, err := ScanView(t.Context(), binaryFixture(baseTetra()), false); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty scan: %#v, error: %v", empty, err)
	}
	if _, _, _, err := ScanView(cancelAfter(t, 1), data, false); !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancellation")
	}
}
