package images

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
	"time"

	"golang.org/x/image/bmp"
)

func decodeProcessed(t *testing.T, processed *ProcessedImage) image.Image {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(processed.Data)
	if err != nil {
		t.Fatal(err)
	}
	if processed.ByteLength != len(data) {
		t.Fatalf("byteLength = %d, decoded = %d", processed.ByteLength, len(data))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != processed.Width || img.Bounds().Dy() != processed.Height {
		t.Fatalf("reported %dx%d, decoded %dx%d", processed.Width, processed.Height, img.Bounds().Dx(), img.Bounds().Dy())
	}
	return img
}

func makeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestProcessImageSmallPNGStaysPNG(t *testing.T) {
	data := makePNG(t, 100, 50, false)
	processed, err := ProcessImage(context.Background(), ImageProcessingRequest{Bytes: data})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.MediaType != MediaTypePNG {
		t.Fatalf("mediaType = %s, want png (preservePng)", processed.MediaType)
	}
	if processed.Width != 100 || processed.Height != 50 {
		t.Fatalf("dimensions = %dx%d", processed.Width, processed.Height)
	}
	if processed.ScreenWidth != 100 || processed.ScreenHeight != 50 {
		t.Fatalf("screen = %dx%d", processed.ScreenWidth, processed.ScreenHeight)
	}
	decodeProcessed(t, processed)
}

func TestProcessImageJPEGInputUsesJPEG(t *testing.T) {
	data := makeJPEG(t, 300, 200)
	processed, err := ProcessImage(context.Background(), ImageProcessingRequest{Bytes: data})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.MediaType != MediaTypeJPEG {
		t.Fatalf("mediaType = %s, want jpeg", processed.MediaType)
	}
	if processed.Width != 300 || processed.Height != 200 {
		t.Fatalf("dimensions = %dx%d", processed.Width, processed.Height)
	}
}

func TestProcessImageGIFInputPreservesPNG(t *testing.T) {
	img := image.NewPaletted(image.Rect(0, 0, 60, 40), color.Palette{color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	processed, err := ProcessImage(context.Background(), ImageProcessingRequest{Bytes: buf.Bytes()})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.MediaType != MediaTypePNG {
		t.Fatalf("mediaType = %s, want png for gif source", processed.MediaType)
	}
}

func TestProcessImageRejectsUnsupportedFormat(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	var buf bytes.Buffer
	if err := bmp.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := ProcessImage(t.Context(), ImageProcessingRequest{Bytes: buf.Bytes()}); err == nil || err.Error() != "Unsupported image format." {
		t.Fatalf("expected unsupported format, got %v", err)
	}
}

func TestProcessImagePixelLimit(t *testing.T) {
	data := []byte("GIF89a\x00\x00\x00\x00\x00\x00\x00")
	binary.LittleEndian.PutUint16(data[6:], 10001)
	binary.LittleEndian.PutUint16(data[8:], 10000)
	if _, err := ProcessImage(t.Context(), ImageProcessingRequest{Bytes: data}); err == nil || err.Error() != "Image exceeds the pixel limit." {
		t.Fatalf("expected pixel limit error, got %v", err)
	}
}

func TestProcessImageCancelWhileQueued(t *testing.T) {
	queue <- struct{}{}
	defer func() { <-queue }()
	reason := errors.New("cancel queued image")
	ctx, cancel := context.WithTimeoutCause(t.Context(), 10*time.Millisecond, reason)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := ProcessImage(ctx, ImageProcessingRequest{})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, reason) {
			t.Fatalf("expected cancellation cause, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("queued job blocked cancellation")
	}
}

func TestProcessImageDownscalesToMaxDimension(t *testing.T) {
	data := makePNG(t, 2100, 1400, true)
	processed, err := ProcessImage(context.Background(), ImageProcessingRequest{Bytes: data})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.Width != 2000 {
		t.Fatalf("width = %d, want 2000 (scale by max dimension)", processed.Width)
	}
	wantHeight := 1333 // round(1400 * 2000/2100)
	if processed.Height != wantHeight {
		t.Fatalf("height = %d, want %d", processed.Height, wantHeight)
	}
	if processed.ByteLength > MaxImageBytesPassthrough {
		t.Fatalf("byteLength %d exceeds cap", processed.ByteLength)
	}
}

func TestProcessImageScreenshotResize(t *testing.T) {
	data := makePNG(t, 800, 600, false)
	processed, err := ProcessScreenshot(context.Background(), data, ScreenshotOptions{
		ScreenWidth: 1600, ScreenHeight: 1200,
		MaxWidth: 800, MaxHeight: 600,
		CoordinateScaleX: 1, CoordinateScaleY: 1,
	})
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	// scale = min(1, 800/1600, 600/1200) = 0.5 → target 800x600, matching the
	// image, so no resize happens; the screen fields keep the reported values.
	if processed.MediaType != MediaTypePNG || processed.Width != 800 || processed.Height != 600 {
		t.Fatalf("processed = %+v", processed)
	}
	if processed.ScreenWidth != 1600 || processed.ScreenHeight != 1200 {
		t.Fatalf("screen = %dx%d", processed.ScreenWidth, processed.ScreenHeight)
	}
}

func TestProcessImageScreenshotResizeDown(t *testing.T) {
	data := makePNG(t, 1600, 1200, false)
	processed, err := ProcessScreenshot(context.Background(), data, ScreenshotOptions{
		ScreenWidth: 1600, ScreenHeight: 1200,
		MaxWidth: 800, MaxHeight: 600,
		CoordinateScaleX: 1, CoordinateScaleY: 1,
	})
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	if processed.Width != 800 || processed.Height != 600 {
		t.Fatalf("dimensions = %dx%d, want 800x600", processed.Width, processed.Height)
	}
}

func TestProcessImageScreenshotRegion(t *testing.T) {
	data := makePNG(t, 1000, 1000, false)
	processed, err := ProcessScreenshot(context.Background(), data, ScreenshotOptions{
		ScreenWidth: 1000, ScreenHeight: 1000,
		MaxWidth: 1000, MaxHeight: 1000,
		Region:           []int{100, 100, 200, 250},
		CoordinateScaleX: 1, CoordinateScaleY: 1,
	})
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	if processed.Width != 100 || processed.Height != 150 {
		t.Fatalf("crop dimensions = %dx%d, want 100x150", processed.Width, processed.Height)
	}
	if processed.ScreenWidth != 1000 || processed.ScreenHeight != 1000 {
		t.Fatalf("screen = %dx%d", processed.ScreenWidth, processed.ScreenHeight)
	}
}

func TestProcessImageScreenshotRegionWithCoordinateScale(t *testing.T) {
	// A retina-style screenshot: image is 2x the screen coordinate space.
	data := makePNG(t, 2000, 2000, false)
	processed, err := ProcessScreenshot(context.Background(), data, ScreenshotOptions{
		ScreenWidth: 2000, ScreenHeight: 2000,
		MaxWidth: 2000, MaxHeight: 2000,
		Region:           []int{50, 60, 150, 160},
		CoordinateScaleX: 2, CoordinateScaleY: 2,
	})
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	// x = round(round(50*2) * (2000/2000)) = 100; endX = 300 → width 200.
	// y = round(round(60*2) * 1) = 120; endY = 320 → height 200.
	if processed.Width != 200 || processed.Height != 200 {
		t.Fatalf("crop = %dx%d, want 200x200", processed.Width, processed.Height)
	}
}

func TestScreenshotCropWithDifferentCaptureAndScreenSizes(t *testing.T) {
	processed, err := ProcessScreenshot(t.Context(), makeJPEG(t, 1280, 800), ScreenshotOptions{
		ScreenWidth: 800, ScreenHeight: 600,
		MaxWidth: 400, MaxHeight: 300,
		Region:           []int{50, 60, 250, 210},
		CoordinateScaleX: 2, CoordinateScaleY: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if processed.MediaType != MediaTypePNG || processed.ScreenWidth != 800 || processed.ScreenHeight != 600 {
		t.Fatalf("got %s for screen %dx%d", processed.MediaType, processed.ScreenWidth, processed.ScreenHeight)
	}
	if bounds := decodeProcessed(t, processed).Bounds(); bounds != image.Rect(0, 0, 640, 400) {
		t.Fatalf("crop bounds = %v", bounds)
	}
}

func TestProcessImageScreenshotDefaultsToImageSize(t *testing.T) {
	data := makePNG(t, 640, 480, false)
	processed, err := ProcessScreenshot(context.Background(), data, ScreenshotOptions{
		ScreenWidth: 0, ScreenHeight: 0,
		MaxWidth: 320, MaxHeight: 240,
		CoordinateScaleX: 1, CoordinateScaleY: 1,
	})
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	if processed.ScreenWidth != 640 || processed.ScreenHeight != 480 {
		t.Fatalf("screen fallback = %dx%d, want image size", processed.ScreenWidth, processed.ScreenHeight)
	}
	if processed.Width != 320 || processed.Height != 240 {
		t.Fatalf("dimensions = %dx%d, want 320x240", processed.Width, processed.Height)
	}
}

func TestProcessImageAbortedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ProcessImage(ctx, ImageProcessingRequest{Bytes: makePNG(t, 10, 10, false)}); err == nil || err.Error() != ImageProcessingAbortedError {
		t.Fatalf("expected aborted error, got %v", err)
	}
}

func TestProcessImageInvalidBytes(t *testing.T) {
	if _, err := ProcessImage(context.Background(), ImageProcessingRequest{Bytes: []byte("not an image")}); err == nil {
		t.Fatal("expected decode error")
	}
}

func BenchmarkProcessImage(b *testing.B) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1600, 900))); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	request := ImageProcessingRequest{
		Bytes:      data,
		Screenshot: &ScreenshotOptions{ScreenWidth: 1600, ScreenHeight: 900, MaxWidth: 800, MaxHeight: 450},
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := ProcessImage(b.Context(), request); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAnimatedWebP(t *testing.T) {
	data, err := os.ReadFile("testdata/animated.webp")
	if err != nil {
		t.Fatal(err)
	}
	output, err := ProcessScreenshot(t.Context(), data, ScreenshotOptions{MaxWidth: 32, MaxHeight: 24})
	if err != nil {
		t.Fatal(err)
	}
	img := decodeProcessed(t, output)
	if img.Bounds() != image.Rect(0, 0, 32, 24) {
		t.Fatal(img.Bounds())
	}
	for _, pt := range []image.Point{{0, 0}, {7, 4}, {8, 4}, {23, 19}, {24, 20}} {
		want := color.NRGBA{}
		if pt.In(image.Rect(8, 4, 24, 20)) {
			want = color.NRGBA{R: 255, A: 255}
		}
		if got := color.NRGBAModel.Convert(img.At(pt.X, pt.Y)); got != want {
			t.Fatalf("%v: got %v, want %v", pt, got, want)
		}
	}
	for _, offset := range []int{48, 52, 58, 76} {
		bad := bytes.Clone(data)
		bad[offset] = 0xff
		if _, err := ProcessImage(t.Context(), ImageProcessingRequest{Bytes: bad}); err == nil {
			t.Fatalf("accepted invalid frame at %d", offset)
		}
	}
}

type cancelOnRead struct {
	image.Image
	cancel context.CancelFunc
}

func (img cancelOnRead) At(x, y int) color.Color {
	img.cancel()
	return img.Image.At(x, y)
}

func TestCancelDuringImageProcessing(t *testing.T) {
	for _, tc := range []struct {
		mime  string
		width int
	}{
		{"image/png", 128}, {"image/jpeg", 128}, {"image/png", MaxDimensionPX + 1},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		img := cancelOnRead{image.NewRGBA(image.Rect(0, 0, tc.width, 16)), cancel}
		output, err := compress(ctx, img, tc.mime, false)
		cancel()
		if !errors.Is(err, context.Canceled) || output != nil {
			t.Fatalf("%+v: expected cancellation, got %v", tc, err)
		}
	}
}
