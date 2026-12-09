// Command demo renders the landing page's demo video with MyGo's render
// plugin. The phone, the Mac and the Windows PC are mockups. The words on
// clipsync's tile and toast are the Android app's own.
//
//	go run ./scripts/demo                              # docs/assets/demo-{light,dark}[-mobile].mp4 and posters
//	go run ./scripts/demo -stills 4.8,14 -o /tmp/demo  # PNGs of frames at those seconds
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	stageW, stageH = 1200, 600 // DIPs, drawn at 2x
	fps            = 60
)

// posterAt is the frame for posters: the code is in and verified.
var posterAt = T.verified + 0.8

func main() {
	out := flag.String("o", "docs/assets", "directory for the videos and posters, or for the stills")
	only := flag.String("theme", "", "light or dark (both when empty)")
	layout := flag.String("layout", "", "desktop or mobile (both when empty)")
	stills := flag.String("stills", "", "seconds to draw as PNGs, comma separated")
	blur := flag.Int("blur", 6, "motion blur samples, 0 for none")
	flag.Parse()

	for _, mobile := range []bool{false, true} {
		if *layout != "" && *layout != layoutName(mobile) {
			continue
		}
		for _, dark := range []bool{false, true} {
			if *only != "" && *only != themeName(dark) {
				continue
			}
			name := themeName(dark)
			if mobile {
				name += "-mobile"
			}
			if *stills != "" {
				for _, part := range strings.Split(*stills, ",") {
					sec, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
					if err != nil {
						log.Fatalf("bad still %q: %v", part, err)
					}
					writeImage(filepath.Join(*out, fmt.Sprintf("%s-%05.2f.png", name, sec)), still(dark, mobile, sec))
				}
				continue
			}
			video(composition(dark, mobile, *blur), filepath.Join(*out, "demo-"+name+".mp4"))
			writeImage(filepath.Join(*out, "demo-"+name+"-poster.jpg"), still(dark, mobile, posterAt))
		}
	}
}

func still(dark, mobile bool, sec float64) *image.RGBA {
	img, err := render.Still(composition(dark, mobile, 0), int(math.Round(sec*fps)), render.Options{})
	if err != nil {
		log.Fatal(err)
	}
	return img
}

func video(comp render.Composition, path string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	name := strings.TrimSuffix(filepath.Base(path), ".mp4")
	master := filepath.Join(os.TempDir(), "clipsync-"+name+".mov")
	err := render.Video(context.Background(), comp, master, render.Options{
		Encoder: render.FFmpeg, Codec: render.ProRes, ConstantFrameRate: true,
		Progress: func(p render.Progress) {
			if p.Done%120 == 0 || p.Done == p.Frames {
				fmt.Printf("\r%s: %d/%d frames", name, p.Done, p.Frames)
			}
		},
	})
	fmt.Println()
	if err != nil {
		log.Fatal(err)
	}
	defer os.Remove(master)
	// aq-mode=3 spends bits on dark flat areas. Without it, soft shadows on
	// the dark theme break into visible blocks.
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-i", master,
		"-c:v", "libx264", "-preset", "veryslow", "-crf", "18",
		"-x264-params", "aq-mode=3:deblock=-1,-1:colorprim=bt709:transfer=bt709:colormatrix=bt709",
		"-pix_fmt", "yuv420p", "-movflags", "+faststart", "-an", path)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatalf("encoding %s: %v", path, err)
	}
}

func layoutName(mobile bool) string {
	if mobile {
		return "mobile"
	}
	return "desktop"
}

func themeName(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

func composition(dark, mobile bool, blur int) render.Composition {
	th := themeFor(dark)
	w, h := stageW, stageH
	if mobile {
		w, h = mobileW, mobileH
	}
	return render.Composition{
		Width: w * 2, Height: h * 2, Scale: 2, FPS: fps,
		Frames: int(math.Round(T.end * fps)), Dark: dark, Background: th.bg,
		MotionBlur: render.MotionBlur{Samples: blur},
		View: func(f render.Frame) {
			v := &vid{f: f, th: th, mobile: mobile}
			v.stage()
		},
	}
}

func writeImage(path string, img *image.RGBA) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if strings.HasSuffix(path, ".jpg") {
		err = jpeg.Encode(f, img, &jpeg.Options{Quality: 88})
	} else {
		err = png.Encode(f, img)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// vid is one build of the view. A view runs once per render worker, so
// per-build state lives here, never in globals.
type vid struct {
	f      render.Frame
	th     theme
	mobile bool
}

func (v *vid) t() float64 { return v.f.Seconds() }

func (v *vid) dyn(fn func(t float64) s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr { return fn(v.t()) })
}

func (v *vid) during(a, b float64, body func()) {
	ui.Show(func() bool { t := v.t(); return t >= a && t < b }, body)
}

func clamp(x float64) float64      { return math.Min(1, math.Max(0, x)) }
func lerp(a, b, t float64) float64 { return a + (b-a)*t }
func prog(t, a, b float64) float64 { return clamp((t - a) / (b - a)) }
func f32(x float64) float32        { return float32(x) }

func outCubic(t float64) float64 { return 1 - math.Pow(1-t, 3) }
func inOutCubic(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(-2*t+2, 3)/2
}

// fade is 0 before a, 1 from a+d until b, and 0 again after b+d.
func fade(t, a, b, d float64) float64 {
	return math.Min(prog(t, a, a+d), 1-prog(t, b, b+d))
}

func on(c bool) float64 {
	if c {
		return 1
	}
	return 0
}

func abs(x, y float64) s.Attr {
	return s.Of(s.Position(s.Absolute), s.Left(f32(x)), s.Top(f32(y)))
}

var full = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill))
