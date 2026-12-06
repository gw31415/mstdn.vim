package imageview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"os/exec"
	"runtime"

	"golang.org/x/image/draw"
)

// MaxUploadSize is the longest side of an image uploaded.
const MaxUploadSize = 1200

// ToJPEG makes the image a JPEG of at most MaxUploadSize, on white where
// it is transparent.
func ToJPEG(data []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to load image: %w", err)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w == 0 || h == 0 {
		return nil, errors.New("failed to load image: empty")
	}
	if max(w, h) > MaxUploadSize {
		if w > h {
			w, h = MaxUploadSize, max(1, h*MaxUploadSize/w)
		} else {
			w, h = max(1, w*MaxUploadSize/h), MaxUploadSize
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 92}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Clipboard reads the image of the clipboard with the commands of the
// system: osascript (macOS), wl-paste or xclip (Linux and the BSDs),
// PowerShell (MS-Windows).
func Clipboard(ctx context.Context) ([]byte, error) {
	if runtime.GOOS == "darwin" {
		return clipboardDarwin(ctx)
	}
	var cmds [][]string
	if runtime.GOOS == "windows" {
		cmds = [][]string{{"powershell", "-NoProfile", "-Command",
			"Add-Type -AssemblyName System.Windows.Forms; $i = [System.Windows.Forms.Clipboard]::GetImage(); " +
				"if ($i -eq $null) { exit 1 }; $s = New-Object System.IO.MemoryStream; " +
				"$i.Save($s, [System.Drawing.Imaging.ImageFormat]::Png); " +
				"$o = [Console]::OpenStandardOutput(); $s.WriteTo($o); $o.Flush()"}}
	} else {
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			cmds = append(cmds, []string{"wl-paste", "--no-newline", "--type", "image/png"})
		}
		cmds = append(cmds, []string{"xclip", "-selection", "clipboard", "-target", "image/png", "-out"})
	}
	var errs []error
	for _, c := range cmds {
		out, err := exec.CommandContext(ctx, c[0], c[1:]...).Output()
		if err == nil && len(out) > 0 {
			return out, nil
		}
		errs = append(errs, fmt.Errorf("%s: %v", c[0], err))
	}
	return nil, fmt.Errorf("clipboard has no image (%w)", errors.Join(errs...))
}

func clipboardDarwin(ctx context.Context) ([]byte, error) {
	f, err := os.CreateTemp("", "mstdn-clipboard-*.png")
	if err != nil {
		return nil, err
	}
	f.Close()
	defer os.Remove(f.Name())
	var args []string
	for _, l := range []string{
		"set png to (the clipboard as «class PNGf»)",
		fmt.Sprintf("set f to open for access POSIX file %q with write permission", f.Name()),
		"set eof f to 0",
		"write png to f",
		"close access f",
	} {
		args = append(args, "-e", l)
	}
	if out, err := exec.CommandContext(ctx, "osascript", args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("clipboard has no image: %s", bytes.TrimSpace(out))
	}
	data, err := os.ReadFile(f.Name())
	if err == nil && len(data) == 0 {
		err = errors.New("clipboard has no image")
	}
	return data, err
}
