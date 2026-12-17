package wizard

import (
	"testing"

	"github.com/goedui/goed/ui"
)

func TestReferenceInspiredLayout(t *testing.T) {
	render := fixture(t, Dependencies{
		RequiredBytes: 12 << 20,
		DiskSpace:     func(string) (uint64, uint64, bool) { return 80 << 30, 256 << 30, true },
	})
	nodes := render()
	hero := node(t, nodes, "hero")
	card := node(t, nodes, "install-card")
	header := node(t, nodes, "brand-header")
	steps := node(t, nodes, "step-strip")
	node(t, nodes, "background-grid")
	node(t, nodes, "hero-logo")
	node(t, nodes, "hero-accent")
	node(t, nodes, "location-info")
	node(t, nodes, "storage-bar")
	if hero.X+hero.W >= card.X || hero.Y != card.Y || card.W <= hero.W {
		t.Fatalf("expected balanced left hero / right card layout: hero=(%.0f,%.0f,%.0f,%.0f) card=(%.0f,%.0f,%.0f,%.0f)",
			hero.X, hero.Y, hero.W, hero.H, card.X, card.Y, card.W, card.H)
	}
	if header.Y+header.H > hero.Y || steps.Y < card.Y+card.H {
		t.Fatal("header / progress strip overlaps content")
	}
	if card.Style.Radius != 18 || card.Style.Background != paper || card.Style.Border != line {
		t.Fatal("card must use a light border and white rounded surface")
	}
	theme := Theme()
	if theme.Dark || theme.Background != canvasBg || theme.Button != accent {
		t.Fatal("refined light / royal-blue palette not applied")
	}
}

type styleContext struct {
	paintContext
	lines  []ui.PaintColor
	colors []ui.PaintColor
}

func (c *styleContext) DrawLine(_, _, _, _ float32, color ui.PaintColor, _ float32) {
	c.lines = append(c.lines, color)
}
func (c *styleContext) DrawText(_ string, _, _, _, _ float32, style ui.PaintTextStyle) {
	c.colors = append(c.colors, style.Color)
}
func TestGridFadeAndGradientHeading(t *testing.T) {
	ctx := &styleContext{}
	gridBackground().Props.OnPaint.(func(ui.PaintContext, float32, float32, float32, float32))(ctx, 0, 0, WindowWidth, WindowHeight)
	if len(ctx.lines) < 50 || ctx.lines[0] == ctx.lines[len(ctx.lines)-1] {
		t.Fatal("grid is missing or does not fade")
	}
	gradientTitle("微信界面演示").Props.OnPaint.(func(ui.PaintContext, float32, float32, float32, float32))(ctx, 0, 0, 292, 46)
	if len(ctx.colors) != 6 || ctx.colors[0] == ctx.colors[5] {
		t.Fatal("blue-to-indigo heading not painted")
	}
}
