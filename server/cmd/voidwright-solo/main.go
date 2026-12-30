//go:build js

// voidwright-solo is the server's world built for a browser. src/client-view/solo-worker.ts loads it
// in a background thread. Build it with: npm run build:solo
package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/jackwhelan/voidwright/server/internal/solo"
)

func main() {
	var game *solo.Game
	// Each call answers {send: string[], save: {key: string | null}} or {error}.
	answer := func() any {
		send := js.Global().Get("Array").New()
		for _, m := range game.TakeMessages() {
			send.Call("push", m)
		}
		save := js.Global().Get("Object").New()
		for key, value := range game.TakeChanges() {
			if value == nil {
				save.Set(key, nil)
			} else {
				save.Set(key, *value)
			}
		}
		out := js.Global().Get("Object").New()
		out.Set("send", send)
		out.Set("save", save)
		return out
	}
	fail := func(err error) any { return map[string]any{"error": err.Error()} }
	js.Global().Set("voidwrightSolo", map[string]any{
		"open": js.FuncOf(func(_ js.Value, args []js.Value) any {
			var save map[string]string
			err := json.Unmarshal([]byte(args[1].String()), &save)
			if err == nil {
				game, err = solo.Open(uint32(args[0].Int()), save)
			}
			if err != nil {
				return fail(err)
			}
			return answer()
		}),
		"message": js.FuncOf(func(_ js.Value, args []js.Value) any {
			game.Message(args[0].String())
			return answer()
		}),
		"tick": js.FuncOf(func(_ js.Value, args []js.Value) any {
			game.Tick(args[0].Float())
			return answer()
		}),
		"save": js.FuncOf(func(js.Value, []js.Value) any {
			game.Save()
			return answer()
		}),
	})
	select {}
}
