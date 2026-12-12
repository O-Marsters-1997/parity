package baseline

type Reason string

const (
	ReasonRegressed          Reason = "regressed"
	ReasonPrototypeMoved     Reason = "prototype_moved"
	ReasonEnvironmentDiffers Reason = "environment_differs"
	ReasonNoBaseline         Reason = "no_baseline"
	ReasonDataMismatch       Reason = "data_mismatch"
	ReasonUnserved           Reason = "unserved"
)

func Classify(dataMismatches, unserved int, noBaseline bool, d *Delta, prototypeDrift, envDrift bool) Reason {
	switch {
	case envDrift:
		return ReasonEnvironmentDiffers
	case dataMismatches > 0:
		return ReasonDataMismatch
	case unserved > 0:
		return ReasonUnserved
	case noBaseline:
		return ReasonNoBaseline
	case d != nil && d.Verdict == VerdictRegressed && prototypeDrift:
		return ReasonPrototypeMoved
	}
	return ReasonRegressed
}
