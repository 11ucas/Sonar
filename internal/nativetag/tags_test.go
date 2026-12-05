package nativetag

import (
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	want := []provider.NativeTag{
		{Name: "Inbox", Color: 0},
		{Name: "客户 发票", Color: 4},
		{Name: "needs-review", Color: 7},
	}
	data, err := Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d tags, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tag %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestEncodeDecodeEmpty(t *testing.T) {
	data, err := Encode(nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("got %+v, want no tags", got)
	}
}

func TestDecodeNameOnlyIsUncolored(t *testing.T) {
	data, err := Encode([]provider.NativeTag{{Name: "Plain"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Plain" || got[0].Color != 0 {
		t.Fatalf("unexpected tags: %+v", got)
	}
}

func TestValidateRejectsInvalidTags(t *testing.T) {
	cases := [][]provider.NativeTag{
		{{Name: ""}},
		{{Name: "bad\nname"}},
		{{Name: "bad", Color: 8}},
		{{Name: "Same"}, {Name: " same ", Color: 1}},
	}
	for _, tags := range cases {
		if err := Validate(tags); err == nil {
			t.Fatalf("expected validation error for %+v", tags)
		}
	}
}

func TestEncodeDecodeAllColorsSpacesAndEmoji(t *testing.T) {
	want := []provider.NativeTag{
		{Name: "客户 发票", Color: 0},
		{Name: "Gray archive", Color: 1},
		{Name: "Green 🚀", Color: 2},
		{Name: "Purple", Color: 3},
		{Name: "Blue", Color: 4},
		{Name: "Yellow", Color: 5},
		{Name: "Red", Color: 6},
		{Name: "Orange", Color: 7},
	}
	data, err := Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d tags, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tag %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestDecodeRejectsMalformedPlist(t *testing.T) {
	valid, err := Encode([]provider.NativeTag{{Name: "Work", Color: 4}})
	if err != nil {
		t.Fatal(err)
	}
	rootOffset := 8
	badRoot := append([]byte(nil), valid...)
	badRoot[rootOffset] = 0xD0
	cases := [][]byte{
		nil,
		[]byte("bplist00"),
		valid[:len(valid)-8],
		badRoot,
	}
	for _, data := range cases {
		if _, err := Decode(data); err == nil {
			t.Fatalf("expected decode error for %d-byte fixture", len(data))
		}
	}
}
