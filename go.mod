module github.com/AutarInc/pqindex

go 1.26

// The exact Go release builds use (CI, releases, the workflows read it): the standard library is the scanner's only
// dependency, so an upgrade is a commit here, not a new patch release picked up by chance.
toolchain go1.27.5
