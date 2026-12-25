package images

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"slices"
	"time"

	"golang.org/x/image/draw"
)

// queue serializes ProcessImage calls like the reference `pending` chain.
var queue = make(chan struct{}, 1)

func abortError(ctx context.Context) error {
	if cause := context.Cause(ctx); cause != nil && cause != context.Canceled {
		return cause
	}
	return errors.New(ImageProcessingAbortedError)
}

// ProcessImage decodes and compresses an image (or applies the screenshot
// pipeline) under the reference's serialization, 120s timeout and abort
// semantics.
func ProcessImage(ctx context.Context, request ImageProcessingRequest) (*ProcessedImage, error) {
	if err := ctx.Err(); err != nil {
		return nil, abortError(ctx)
	}
	select {
	case queue <- struct{}{}:
	case <-ctx.Done():
		return nil, abortError(ctx)
	}
	if err := ctx.Err(); err != nil {
		<-queue
		return nil, abortError(ctx)
	}

	// Defensive copy, mirroring Uint8Array.from(request.bytes).
	request.Bytes = bytes.Clone(request.Bytes)
	if request.Screenshot != nil {
		options := *request.Screenshot
		options.Region = slices.Clone(options.Region)
		request.Screenshot = &options
	}

	runCtx, cancel := context.WithTimeout(ctx, ImageWorkerTimeoutMS*time.Millisecond)
	defer cancel()

	type outcome struct {
		processed *ProcessedImage
		err       error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() { <-queue }()
		processed, err := processRequest(runCtx, request)
		done <- outcome{processed, err}
	}()
	select {
	case result := <-done:
		if ctx.Err() != nil {
			return nil, abortError(ctx)
		}
		if runCtx.Err() != nil {
			return nil, errors.New(ImageWorkerTimeoutError)
		}
		return result.processed, result.err
	case <-runCtx.Done():
		if ctx.Err() != nil {
			return nil, abortError(ctx)
		}
		return nil, errors.New(ImageWorkerTimeoutError)
	}
}

func processRequest(ctx context.Context, request ImageProcessingRequest) (*ProcessedImage, error) {
	img, mime, err := decodeImage(ctx, request.Bytes)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	options := request.Screenshot
	if options == nil {
		return compress(ctx, img, mime, false)
	}

	bounds := img.Bounds()
	screenWidth := options.ScreenWidth
	if screenWidth <= 0 {
		screenWidth = bounds.Dx()
	}
	screenHeight := options.ScreenHeight
	if screenHeight <= 0 {
		screenHeight = bounds.Dy()
	}
	if options.Region != nil {
		if len(options.Region) < 4 {
			return nil, errors.New("Screenshot region requires [left, top, right, bottom].")
		}
		scaleX := float64(bounds.Dx()) / float64(screenWidth)
		scaleY := float64(bounds.Dy()) / float64(screenHeight)
		left, top, right, bottom := options.Region[0], options.Region[1], options.Region[2], options.Region[3]
		x := clampInt(0, bounds.Dx()-1, jsRound(jsRoundFloat(float64(left)*options.CoordinateScaleX)*scaleX))
		y := clampInt(0, bounds.Dy()-1, jsRound(jsRoundFloat(float64(top)*options.CoordinateScaleY)*scaleY))
		endX := max(x+1, clampUpper(bounds.Dx(), jsRound(jsRoundFloat(float64(right)*options.CoordinateScaleX)*scaleX)))
		endY := max(y+1, clampUpper(bounds.Dy(), jsRound(jsRoundFloat(float64(bottom)*options.CoordinateScaleY)*scaleY)))
		img = cropImage(img, x, y, endX-x, endY-y)
	} else {
		scale := math.Min(1, math.Min(float64(options.MaxWidth)/float64(screenWidth), float64(options.MaxHeight)/float64(screenHeight)))
		width := max(1, jsRound(float64(screenWidth)*scale))
		height := max(1, jsRound(float64(screenHeight)*scale))
		if width > MaxImagePixels/height {
			return nil, errors.New("Screenshot exceeds the pixel limit.")
		}
		if width != img.Bounds().Dx() || height != img.Bounds().Dy() {
			img = resizeImage(img, width, height)
		}
	}

	output, err := encode(ctx, img, MediaTypePNG, 0)
	if err != nil {
		return nil, err
	}
	if output == nil {
		output, err = compress(ctx, img, mime, true)
		if err != nil {
			return nil, err
		}
	}
	output.ScreenWidth = screenWidth
	output.ScreenHeight = screenHeight
	return output, nil
}

// jsRound mirrors Math.round (half toward +inf) for the positive values used
// by the dimension math.
func jsRound(value float64) int {
	return int(math.Floor(value + 0.5))
}

func jsRoundFloat(value float64) float64 {
	return math.Floor(value + 0.5)
}

func clampInt(lower, upper, value int) int {
	return max(lower, min(upper, value))
}

func clampUpper(upper, value int) int {
	return min(upper, value)
}

func decodeImage(ctx context.Context, data []byte) (image.Image, string, error) {
	if _, ok := SniffMediaType(data); !ok {
		return nil, "", errors.New("Unsupported image format.")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > MaxImagePixels/config.Height {
		return nil, "", errors.New("Image exceeds the pixel limit.")
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if format == "webp" && len(data) >= 30 && string(data[12:16]) == "VP8X" && data[20]&2 != 0 {
		img, err := decodeFirstWebPFrame(ctx, data, config)
		return img, "image/webp", err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, "image/" + format, err
}

// compress mirrors the worker's compress(): scale to MaxDimensionPX, prefer
// PNG for png/gif sources, then descending JPEG qualities, halving dimensions
// per attempt, three attempts total.
func compress(ctx context.Context, img image.Image, mime string, triedPNG bool) (*ProcessedImage, error) {
	bounds := img.Bounds()
	origW, origH := bounds.Dx(), bounds.Dy()
	scale := math.Min(1, math.Min(float64(MaxDimensionPX)/float64(origW), float64(MaxDimensionPX)/float64(origH)))
	width := max(1, jsRound(float64(origW)*scale))
	height := max(1, jsRound(float64(origH)*scale))
	preservePng := mime == "image/png" || mime == "image/gif"

	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resized := img
		if width != origW || height != origH {
			resized = resizeImage(img, width, height)
		}
		if preservePng && (!triedPNG || width != origW || height != origH) {
			if output, err := encode(ctx, resized, MediaTypePNG, 0); err != nil || output != nil {
				return output, err
			}
		}
		for _, quality := range []int{80, 60, 40, 20} {
			if output, err := encode(ctx, resized, MediaTypeJPEG, quality); err != nil || output != nil {
				return output, err
			}
		}
		width = max(1, jsRound(float64(width)/2))
		height = max(1, jsRound(float64(height)/2))
	}
	return nil, errors.New("Unable to compress image under the API limit.")
}

func resizeImage(img image.Image, width, height int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	return dst
}

func cropImage(img image.Image, x, y, width, height int) image.Image {
	source := image.Rect(x, y, x+width, y+height)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Src.Draw(dst, dst.Bounds(), img, source.Min)
	return dst
}

var errEncodedTooLarge = errors.New("encoded image exceeds byte limit")

type imageWriter struct {
	ctx context.Context
	buf bytes.Buffer
}

func (w *imageWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > MaxImageBytesPassthrough-w.buf.Len() {
		return 0, errEncodedTooLarge
	}
	return w.buf.Write(p)
}

// A nil result without an error means the next compression attempt is needed.
func encode(ctx context.Context, img image.Image, mediaType ImageMediaType, quality int) (*ProcessedImage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := imageWriter{ctx: ctx}
	var err error
	if mediaType == MediaTypePNG {
		encoder := png.Encoder{CompressionLevel: png.BestCompression}
		err = encoder.Encode(&out, img)
	} else {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: quality})
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(err, errEncodedTooLarge) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return resultOf(out.buf.Bytes(), mediaType, img), nil
}

func resultOf(data []byte, mediaType ImageMediaType, img image.Image) *ProcessedImage {
	bounds := img.Bounds()
	return &ProcessedImage{
		Data:         base64.StdEncoding.EncodeToString(data),
		MediaType:    mediaType,
		ByteLength:   len(data),
		Width:        bounds.Dx(),
		Height:       bounds.Dy(),
		ScreenWidth:  bounds.Dx(),
		ScreenHeight: bounds.Dy(),
	}
}
