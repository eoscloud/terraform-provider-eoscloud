package featureflag

import (
	"context"
	"testing"

	"github.com/open-feature/go-sdk/openfeature"
)

var (
	ctx     = context.Background()
	evalCtx = openfeature.FlattenedContext{}
)

func TestMetadata(t *testing.T) {
	p := NewEnvProvider(nil)
	if got := p.Metadata().Name; got != "env-provider" {
		t.Errorf("Metadata().Name = %q, want %q", got, "env-provider")
	}
}

func TestHooks(t *testing.T) {
	p := NewEnvProvider(nil)
	if hooks := p.Hooks(); hooks != nil {
		t.Errorf("Hooks() = %v, want nil", hooks)
	}
}

func TestBooleanEvaluation(t *testing.T) {
	t.Run("returns env value when bound and set", func(t *testing.T) {
		t.Setenv("MY_FLAG", "true")
		p := NewEnvProvider(map[string]string{"flag.a": "MY_FLAG"})
		res := p.BooleanEvaluation(ctx, "flag.a", false, evalCtx)
		if !res.Value {
			t.Errorf("Value = %v, want true", res.Value)
		}
		if res.Reason != openfeature.StaticReason {
			t.Errorf("Reason = %v, want %v", res.Reason, openfeature.StaticReason)
		}
		if res.ResolutionError != (openfeature.ResolutionError{}) {
			t.Errorf("ResolutionError = %v, want empty", res.ResolutionError)
		}
	})

	t.Run("returns default when flag is not bound", func(t *testing.T) {
		p := NewEnvProvider(nil)
		res := p.BooleanEvaluation(ctx, "flag.missing", true, evalCtx)
		if !res.Value {
			t.Errorf("Value = %v, want true (default)", res.Value)
		}
		if res.Reason != openfeature.ErrorReason {
			t.Errorf("Reason = %v, want %v", res.Reason, openfeature.ErrorReason)
		}
	})

	t.Run("returns default when bound env var is unset", func(t *testing.T) {
		p := NewEnvProvider(map[string]string{"flag.a": "UNSET_ENV_VAR_XYZ"})
		res := p.BooleanEvaluation(ctx, "flag.a", true, evalCtx)
		if !res.Value {
			t.Errorf("Value = %v, want true (default)", res.Value)
		}
		if res.Reason != openfeature.ErrorReason {
			t.Errorf("Reason = %v, want %v", res.Reason, openfeature.ErrorReason)
		}
	})

	t.Run("returns default when bound env var is not a valid bool", func(t *testing.T) {
		t.Setenv("MY_FLAG", "not-a-bool")
		p := NewEnvProvider(map[string]string{"flag.a": "MY_FLAG"})
		res := p.BooleanEvaluation(ctx, "flag.a", false, evalCtx)
		if res.Value {
			t.Errorf("Value = %v, want false (default)", res.Value)
		}
		if res.Reason != openfeature.ErrorReason {
			t.Errorf("Reason = %v, want %v", res.Reason, openfeature.ErrorReason)
		}
	})

	t.Run("returns false when env var is set to a falsy value", func(t *testing.T) {
		t.Setenv("MY_FLAG", "false")
		p := NewEnvProvider(map[string]string{"flag.a": "MY_FLAG"})
		res := p.BooleanEvaluation(ctx, "flag.a", true, evalCtx)
		if res.Value {
			t.Errorf("Value = %v, want false", res.Value)
		}
		if res.Reason != openfeature.StaticReason {
			t.Errorf("Reason = %v, want %v", res.Reason, openfeature.StaticReason)
		}
	})
}

func TestUnsupportedEvaluations(t *testing.T) {
	p := NewEnvProvider(map[string]string{"flag.a": "MY_FLAG"})

	if res := p.StringEvaluation(ctx, "flag.a", "default", evalCtx); res.Value != "default" || res.Reason != openfeature.ErrorReason {
		t.Errorf("StringEvaluation = %+v, want default value with ErrorReason", res)
	}
	if res := p.FloatEvaluation(ctx, "flag.a", 1.5, evalCtx); res.Value != 1.5 || res.Reason != openfeature.ErrorReason {
		t.Errorf("FloatEvaluation = %+v, want default value with ErrorReason", res)
	}
	if res := p.IntEvaluation(ctx, "flag.a", int64(42), evalCtx); res.Value != 42 || res.Reason != openfeature.ErrorReason {
		t.Errorf("IntEvaluation = %+v, want default value with ErrorReason", res)
	}
	sentinel := struct{ X int }{X: 1}
	if res := p.ObjectEvaluation(ctx, "flag.a", sentinel, evalCtx); res.Value != any(sentinel) || res.Reason != openfeature.ErrorReason {
		t.Errorf("ObjectEvaluation = %+v, want default value with ErrorReason", res)
	}
}
