package serverboot

import (
	"errors"
	"testing"

	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
)

// TestRunBoundedPaymentIntent_RestartsThenSucceeds proves the internal restart
// sentinel is bounded and every other error is returned unchanged.
func TestRunBoundedPaymentIntent_RestartsThenSucceeds(t *testing.T) {
	attempts := 0
	want := &paymentrepo.Payment{}
	got, err := runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		attempts++
		if attempts < 3 {
			return nil, errPaymentIntentRestart
		}
		return want, nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatal("expected the successful attempt result")
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

// TestRunBoundedPaymentIntent_Exhaustion proves bounded contention never leaks
// an infinite restart loop and never returns a fake payment.
func TestRunBoundedPaymentIntent_Exhaustion(t *testing.T) {
	attempts := 0
	_, err := runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		attempts++
		return nil, errPaymentIntentRestart
	})
	if !errors.Is(err, ErrPaymentIntentContention) {
		t.Fatalf("err = %v, want ErrPaymentIntentContention", err)
	}
	if attempts != maxPaymentIntentAttempts {
		t.Fatalf("attempts = %d, want %d", attempts, maxPaymentIntentAttempts)
	}
}

// TestRunBoundedPaymentIntent_NonRestartError proves ordinary errors are not
// retried or converted into contention.
func TestRunBoundedPaymentIntent_NonRestartError(t *testing.T) {
	sentinel := errors.New("billing is not pending")
	attempts := 0
	_, err := runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		attempts++
		return nil, sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want sentinel", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}
