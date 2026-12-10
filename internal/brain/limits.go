package brain

import "context"

// SetWriteGate installs a check that every new memory has to pass, such as a
// limit on how many an account may keep. Call it before the brain serves work.
func (b *Brain) SetWriteGate(gate func(context.Context) error) { b.writeGate = gate }

func (b *Brain) allowWrite(ctx context.Context) error {
	if b.writeGate == nil {
		return nil
	}
	return b.writeGate(ctx)
}
