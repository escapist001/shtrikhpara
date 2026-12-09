package main

import (
	"io/fs"
	"syscall/js"

	"github.com/escapist001/shtrikhpara/internal/revision"
	"github.com/escapist001/shtrikhpara/internal/studio"
)

func main() {
	js.Global().Set("revisionEvaluate", js.FuncOf(evaluate))
	js.Global().Set("studioExecute", js.FuncOf(studioExecute))
	select {}
}

func evaluate(_ js.Value, args []js.Value) any {
	files := args[0]
	read := func(name string) ([]byte, error) {
		value := files.Get(name)
		if value.IsUndefined() {
			return nil, fs.ErrNotExist
		}
		data := make([]byte, value.Length())
		js.CopyBytesToGo(data, value)
		return data, nil
	}
	decisions, err := revision.DecodeDecisions([]byte(args[1].String()))
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	data, err := revision.Render(read, decisions)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"json": string(data)}
}

func studioExecute(_ js.Value, args []js.Value) any {
	if len(args) != 2 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeString {
		return map[string]any{"error": "expected an operation and JSON input"}
	}
	out, err := studio.Execute(args[0].String(), []byte(args[1].String()))
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"json": string(out)}
}
