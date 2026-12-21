package testutil

import (
	"errors"
	"reflect"
	"testing"

	"github.com/steipete/spogo/internal/spotify"
)

var _ spotify.API = (*SpotifyMock)(nil)

// Every mock method must reject missing handlers and forward its own handler's error.
func TestSpotifyMockDispatch(t *testing.T) {
	mockType := reflect.TypeOf(&SpotifyMock{})
	for i := range mockType.NumMethod() {
		name := mockType.Method(i).Name
		t.Run(name, func(t *testing.T) {
			mock := reflect.ValueOf(&SpotifyMock{})
			method := mock.MethodByName(name)
			handler := mock.Elem().FieldByName(name + "Fn")
			if !handler.IsValid() || handler.Type() != method.Type() {
				t.Fatalf("missing or incompatible %sFn", name)
			}
			args := make([]reflect.Value, method.Type().NumIn())
			args[0] = reflect.ValueOf(t.Context())
			for i := 1; i < len(args); i++ {
				args[i] = reflect.Zero(method.Type().In(i))
			}
			check := func(want error) {
				t.Helper()
				got := method.Call(args)
				if err, _ := got[len(got)-1].Interface().(error); !errors.Is(err, want) {
					t.Fatalf("%s returned %v, want %v", name, err, want)
				}
			}
			check(ErrNotImplemented)
			sentinel := errors.New(name)
			handler.Set(reflect.MakeFunc(handler.Type(), func(input []reflect.Value) []reflect.Value {
				if input[0].Interface() != t.Context() {
					t.Fatal("lost caller context")
				}
				results := make([]reflect.Value, method.Type().NumOut())
				for i := range results {
					results[i] = reflect.Zero(method.Type().Out(i))
				}
				results[len(results)-1] = reflect.ValueOf(sentinel)
				return results
			}))
			check(sentinel)
		})
	}
}
