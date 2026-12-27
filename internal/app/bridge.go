package app

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
)

type request struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type response struct {
	ID    int64  `json:"id"`
	Data  any    `json:"data"`
	Error string `json:"error,omitempty"`
}

type event struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

func EncodeEvent(name string, payload any) ([]byte, error) {
	return json.Marshal(event{name, payload})
}

func (a *App) Handle(ctx context.Context, message string, reply func([]byte)) {
	var r request
	if err := json.Unmarshal([]byte(message), &r); err != nil || r.ID <= 0 {
		a.Log.Warn("mensagem inválida da interface")
		return
	}
	go func() {
		answer := response{ID: r.ID}
		defer func() {
			if failure := recover(); failure != nil {
				a.Log.Error("falha inesperada", "pedido", r.Method, "erro", fmt.Sprint(failure), "pilha", string(debug.Stack()))
				answer.Data, answer.Error = nil, errUnexpected.Error()
			}
			encoded, err := json.Marshal(answer)
			if err != nil {
				a.Log.Error("resposta inválida", "pedido", r.Method, "erro", err)
				encoded, _ = json.Marshal(response{ID: r.ID, Error: errUnexpected.Error()})
			}
			reply(encoded)
		}()
		data, err := a.Call(ctx, r.Method, r.Params)
		if err != nil {
			answer.Error = err.Error()
			return
		}
		answer.Data = data
	}()
}
