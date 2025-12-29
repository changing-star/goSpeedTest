module speedtest

replace example.com/stats => ./stats

replace example.com/lib => ./lib

replace example.com/cli => ./cli

go 1.25.5

require (
	example.com/lib v0.0.0-00010101000000-000000000000
	example.com/stats v0.0.0-00010101000000-000000000000
)
