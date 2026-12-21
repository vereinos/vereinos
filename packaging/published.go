package packaging

import _ "embed"

// PublishedModuleDigests is published-module-digests.json: the images of
// beitraege, finanzen, imkerei and spenden the project published since the
// catalog floor, made by scripts/published-module-digests. The core reads
// it (core/internal/capability) to tell modules of the project catalog
// from modules installed by hand.
//
//go:embed published-module-digests.json
var PublishedModuleDigests []byte
