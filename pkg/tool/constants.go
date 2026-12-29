package tool

// Tool constants: threads, rates, depths, timeouts, sleeps. Mirrors the
// original shell implementation's values.
const (
	HTTPXThreads = 25
	HTTPXRate    = 50
	// ResponseSizeToSave caps stored response bodies (bytes).
	ResponseSizeToSave = 20000000

	KatanaConcurrency = 10
	KatanaRate        = 75
	KatanaDepth       = 3
	KatanaTimeout     = 10

	KatanaHeadlessConcurrency = 3
	KatanaHeadlessRate        = 20
	HeadlessDepth             = 3
	HeadlessTimeout           = 15

	// Reduced concurrency for large inputs (shell auto-reduction).
	ReducedKatanaConcurrency = 5
	ReducedKatanaRate        = 50

	SPAThreshold      = 3
	GAUThreads        = 5
	CurlMaxTime       = 10
	JSDownloadTimeout = 30

	// Batch sleeps: protect rate limits and RAM (the shell kept these).
	SleepAlive     = 2 // httpx alive batches, gau batches
	SleepCrawl     = 5 // katana batches
	SleepResponses = 3 // httpx response batches

	// Process-level caps so a hung tool cannot stall the run.
	HTTPXProcessTimeout  = 2 * 60 * 60 // seconds
	KatanaProcessTimeout = 2 * 60 * 60
	GAUProcessTimeout    = 60 * 60
)
