package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"

	cdpruntime "github.com/chromedp/cdproto/runtime"
)

type Page struct {
	ctx    context.Context
	api    string
	cancel context.CancelFunc

	mutex         sync.Mutex
	consoleErrors []string
}

func NewPage(browserCtx context.Context, pageURL string, api string) (*Page, error) {
	ctx, cancel := chromedp.NewContext(browserCtx)
	page := &Page{
		ctx:    ctx,
		api:    api,
		cancel: cancel,
	}

	chromedp.ListenTarget(ctx, func(event any) {
		switch event := event.(type) {
		case *cdpruntime.EventConsoleAPICalled:
			if event.Type == cdpruntime.APITypeError {
				page.addConsoleError("console.error: " + consoleArgs(event.Args))
			}
		case *cdpruntime.EventExceptionThrown:
			page.addConsoleError("exception: " + event.ExceptionDetails.Error())
		}
	})

	readyExpression := fmt.Sprintf("window[%q] != null", api)
	if err := chromedp.Run(ctx,
		chromedp.Navigate(pageURL),
		chromedp.Poll(readyExpression, nil, chromedp.WithPollingTimeout(10*time.Second)),
	); err != nil {
		cancel()
		return nil, err
	}
	return page, nil
}

func (p *Page) Close() {
	p.cancel()
}

func (p *Page) CallString(name string, args ...any) (string, error) {
	var value *string
	if err := p.CallJSON(name, &value, args...); err != nil {
		return "", err
	}
	if value == nil {
		return "", fmt.Errorf("%s.%s returned no string", p.api, name)
	}
	return *value, nil
}

func (p *Page) CallJSON(name string, result any, args ...any) error {
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}
	expression := fmt.Sprintf(`window[%q][%q](...(%s ?? []))`, p.api, name, raw)

	ctx, cancel := context.WithTimeout(p.ctx, 45*time.Second)
	defer cancel()

	return chromedp.Run(ctx, chromedp.Evaluate(expression, result, awaitPromise))
}

func (p *Page) ConsoleErrors() []string {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	return slices.Clone(p.consoleErrors)
}

func (p *Page) addConsoleError(message string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	p.consoleErrors = append(p.consoleErrors, message)
}

func consoleArgs(args []*cdpruntime.RemoteObject) string {
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		switch {
		case arg.Description != "":
			parts = append(parts, arg.Description)
		case len(arg.Value) > 0:
			parts = append(parts, string(arg.Value))
		default:
			parts = append(parts, arg.Type.String())
		}
	}
	return strings.Join(parts, " ")
}

func awaitPromise(params *cdpruntime.EvaluateParams) *cdpruntime.EvaluateParams {
	return params.WithAwaitPromise(true)
}
