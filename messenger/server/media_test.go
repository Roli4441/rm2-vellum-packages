package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShrinkFitsScreenAndIsGrey(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4000, 2000))
	for y := 0; y < 2000; y++ {
		for x := 0; x < 4000; x++ {
			src.Set(x, y, color.RGBA{R: uint8(x), G: 100, B: uint8(y), A: 255})
		}
	}
	var in bytes.Buffer
	if err := jpeg.Encode(&in, src, nil); err != nil {
		t.Fatal(err)
	}
	out, err := shrink(in.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1000 || b.Dy() != 500 {
		t.Fatalf("size %v, want 1000x500", b)
	}
	if _, ok := img.(*image.Gray); !ok {
		t.Fatalf("got %T, want greyscale", img)
	}
}

func TestShrinkTransparentOnWhite(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 10, 10)) // fully transparent, like a sticker's edge
	var in bytes.Buffer
	if err := png.Encode(&in, src); err != nil {
		t.Fatal(err)
	}
	out, err := shrink(in.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, _ := jpeg.Decode(bytes.NewReader(out))
	if g := img.(*image.Gray).GrayAt(5, 5).Y; g < 240 {
		t.Fatalf("transparent pixel came out %d, want white", g)
	}
}

func TestImageURLPicksPreviewOfImages(t *testing.T) {
	if u := imageURL("p", "image/jpeg", "f", "image/jpeg", ""); u != "p" {
		t.Fatalf("got %q", u)
	}
	if u := imageURL("", "", "f", "", "image/png"); u != "f" {
		t.Fatalf("got %q", u)
	}
	if u := imageURL("p", "video/mp4", "f", "video/mp4", "video/mp4"); u != "" {
		t.Fatalf("video taken as image: %q", u)
	}
}

func TestMediaRouteKeepsEscapedSlash(t *testing.T) {
	var got string
	probe := http.NewServeMux()
	probe.HandleFunc("GET /media/{thread}/{msg}/{idx}", func(w http.ResponseWriter, r *http.Request) { got = r.PathValue("msg") })
	h := withSecret("s012345678901234567890123", probe)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/s012345678901234567890123/media/77/mid.$x%2F1/0", nil))
	if got != "mid.$x/1" {
		t.Fatalf("msg = %q", got)
	}
}

// A header that claims a huge picture is refused before it is decoded.
func TestShrinkRefusesHugePicture(t *testing.T) {
	huge := append([]byte("GIF89a"), 0x30, 0x75, 0x30, 0x75, 0, 0, 0)
	if _, err := shrink(huge); err == nil || err.Error() != "image too large" {
		t.Fatalf("got %v", err)
	}
}
