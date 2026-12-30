package browser

import (
	"context"
	"strings"

	"github.com/chromedp/chromedp"
)

type Browser struct {
	Context context.Context

	cancelBrowser   context.CancelFunc
	cancelAllocator context.CancelFunc
}

func StartBrowser(ctx context.Context) (*Browser, error) {
	disableFeatures := strings.Join([]string{
		"site-per-process",
		"Translate",
		"MediaRouter",
		"OptimizationHints",
		"AutofillServerCommunication",
		"BackgroundVideoTrackOptimization",
		"BackgroundVideoPauseOptimization",
		"WebRtcHideLocalIpsWithMdns",
	}, ",")

	options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	options = append(options,
		chromedp.WindowSize(1280, 720),
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"),
		chromedp.Flag("disable-background-media-suspend", true),
		chromedp.Flag("disable-component-update", true),
		chromedp.Flag("disable-features", disableFeatures),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("remote-debugging-address", "127.0.0.1"),
	)

	allocatorCtx, cancelAllocator := chromedp.NewExecAllocator(ctx, options...)
	browserCtx, cancelBrowser := chromedp.NewContext(allocatorCtx)
	if err := chromedp.Run(browserCtx, chromedp.Navigate("about:blank")); err != nil {
		cancelBrowser()
		cancelAllocator()
		return nil, err
	}

	return &Browser{
		Context:         browserCtx,
		cancelBrowser:   cancelBrowser,
		cancelAllocator: cancelAllocator,
	}, nil
}

func (b *Browser) Close() {
	chromedp.Cancel(b.Context) //nolint:errcheck
	b.cancelBrowser()
	b.cancelAllocator()
}
