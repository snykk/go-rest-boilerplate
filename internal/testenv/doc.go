//go:build integration

// Package testenv provides the infrastructure integration tests run against: one Postgres container and one
// Redis container per test binary, each started on first use, in which each test gets a database of its own.
package testenv
