package argentdtl

type EpochClock struct {
	epoch int64
}

func NewEpochClock(start int64) EpochClock {
	if start <= 0 {
		start = 1
	}
	return EpochClock{epoch: start}
}

func (c *EpochClock) Now() int64 {
	return c.epoch
}

func (c *EpochClock) Tick() int64 {
	c.epoch++
	return c.epoch
}

func (c *EpochClock) Advance(delta int64) int64 {
	if delta < 0 {
		delta = 0
	}
	c.epoch += delta
	return c.epoch
}

func (c *EpochClock) Set(epoch int64) int64 {
	if epoch <= 0 {
		epoch = 1
	}
	c.epoch = epoch
	return c.epoch
}
