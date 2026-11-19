package store

// The default varroa thresholds of the module per month (index 0 is
// January): a value above them asks for a treatment. nil means no
// assessment in that month. A keeper's own values replace them per month;
// until the keeper confirms them, the surface marks every row "Vorgabe –
// bitte prüfen" (default – please check), as none of them is a rule for
// every colony. All values: Vorgabe vom Maintainer bestätigt 2026-11-19.
//
// Natural mite fall per day, after the varroa concept of Dr. Pia Aumeier,
// Dr. Gerhard Liebig and Dr. Otto Boecking as the varroa plan of
// Stockkarte shows it (tools/varroa-management, "Befallsschwellen" for
// production colonies): July and August 10 (after the honey harvest),
// September 5 (after feeding), November and December 1 (broodless winter
// phase). May 3, June 5 and October 3 are not in that plan: the spec of
// W1 (factory job imkerei-varroa-6204) fills the months between with them;
// Vorgabe vom Maintainer bestätigt 2026-11-19. January to April: no
// threshold, the plan counts no natural fall then.
var defaultFallPerDay = [12]*float64{
	nil,       // January: none (plan: no count)
	nil,       // February: none
	nil,       // March: none
	nil,       // April: none
	ptr(3.0),  // May: spec W1 (maintainer 2026-11-19), not in the plan
	ptr(5.0),  // June: spec W1 (maintainer 2026-11-19), not in the plan
	ptr(10.0), // July: plan, end of July after the harvest
	ptr(10.0), // August: plan, mid July to mid August
	ptr(5.0),  // September: plan, after feeding
	ptr(3.0),  // October: spec W1 (maintainer 2026-11-19), not in the plan
	ptr(1.0),  // November: plan, broodless winter phase
	ptr(1.0),  // December: plan, broodless winter phase
}

// Mites per 10 g of bees in a sugar roll or alcohol wash (10 g ≈ 100
// bees, so the value is about the infestation in percent): 3 from June to
// September, the common summer threshold of about 3 % for bee samples
// (e.g. Honey Bee Health Coalition, Tools for Varroa Management, 2022). The
// plan of Stockkarte names no threshold for samples ("Bienenproben
// auszuwaschen … liefert keine verlässlicheren Resultate"); spec W1,
// Vorgabe vom Maintainer bestätigt 2026-11-19. The other months: none.
var defaultPer10g = [12]*float64{
	nil, nil, nil, nil, nil,
	ptr(3.0), // June
	ptr(3.0), // July
	ptr(3.0), // August
	ptr(3.0), // September
	nil, nil, nil,
}

func ptr[T any](v T) *T { return &v }
