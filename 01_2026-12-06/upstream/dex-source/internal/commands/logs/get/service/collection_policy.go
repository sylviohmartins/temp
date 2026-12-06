package service

// minFreeGiB preserves the 5 GiB security floor for the existing test-only
// collectors, while allowing the validated v5 transfer policy to raise it.
func (c *collection) minFreeGiB() int {
	if c.policy.MinFreeGiB > 5 {
		return int(c.policy.MinFreeGiB)
	}

	return 5
}
