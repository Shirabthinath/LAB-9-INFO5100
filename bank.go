// Lab 9 - Multi-threading with Go (INFO5100 Application Engineering and Development)
// Author: Shirabthinath Shivaji (NUID 003106986)
//
// A tiny bank account used to show what goes wrong when several goroutines
// touch the same variable, and three ways of dealing with it:
//
//  1. basic    - one plain, non-concurrent withdraw()
//  2. race     - two goroutines call withdraw() with NO protection  -> wrong balance
//  3. mutex    - same two goroutines, now protected by sync.Mutex   -> correct balance
//  4. channel  - goroutines send requests to ONE processor goroutine (double-entry ledger)
//  5. bonus    - deposit() + a third/fourth transaction, run with and without the mutex
//  6. stress   - 100 goroutines x 1000 increments with no sleep, to show the race is real
//
// Usage:
//
//	go run bank.go [basic|race|mutex|channel|bonus|stress|all]     (default: all)
//	go run -race bank.go race                                      (race detector)
package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

const (
	startingBalance = 2000
	// Pretend each transaction needs a moment (fraud check, network call, ...).
	// This sleep sits between "read the balance" and "write the balance", which
	// makes the race condition show up every single time instead of once in a while.
	processingDelay = 100 * time.Millisecond
)

// Shared state used by parts 1-3 and the bonus.
var (
	balance  int        // the shared account balance
	mu       sync.Mutex // protects balance when useMutex is true
	useMutex bool       // lets us run the very same code with and without the lock
)

// ---------------------------------------------------------------------------
// Part 1: the basic, non-concurrent withdraw
// ---------------------------------------------------------------------------

// withdraw takes amount out of the shared balance.
// It is a read-modify-write: read balance, compute new value, write it back.
// If two goroutines interleave between the read and the write, one update is lost.
func withdraw(amount int, source string) {
	if useMutex {
		mu.Lock()
		defer mu.Unlock() // released when withdraw returns
	}

	current := balance          // 1. read
	time.Sleep(processingDelay) // (simulated work - widens the race window)
	updated := current - amount // 2. compute from what we read earlier (possibly stale!)
	balance = updated           // 3. write

	// Print the value THIS goroutine wrote. With the race, the last line printed
	// is not necessarily the value that ends up in balance - the final
	// "Actual final balance" line below is the one to trust.
	fmt.Printf("  %-18s withdrew %5d -> balance now %5d\n", source, amount, updated)
}

// deposit is the mirror image of withdraw (bonus).
func deposit(amount int, source string) {
	if useMutex {
		mu.Lock()
		defer mu.Unlock()
	}

	current := balance
	time.Sleep(processingDelay)
	updated := current + amount
	balance = updated

	fmt.Printf("  %-18s deposited %5d -> balance now %5d\n", source, amount, updated)
}

// ---------------------------------------------------------------------------
// Helpers for running a batch of concurrent transactions
// ---------------------------------------------------------------------------

type action struct {
	isDeposit bool
	amount    int
	source    string
}

// runAll resets the balance, starts one goroutine per action, waits for all of
// them with a WaitGroup, and returns the final balance.
//
// Note: the WaitGroup only makes main() wait until the goroutines have finished.
// It does NOT protect the balance - that is the mutex's job.
func runAll(actions []action, locked bool) int {
	useMutex = locked
	balance = startingBalance

	var wg sync.WaitGroup
	for _, a := range actions {
		wg.Add(1) // one more goroutine to wait for
		go func(a action) {
			defer wg.Done() // tell the WaitGroup this goroutine is finished
			if a.isDeposit {
				deposit(a.amount, a.source)
			} else {
				withdraw(a.amount, a.source)
			}
		}(a) // pass a as an argument so every goroutine gets its own copy
	}
	wg.Wait() // block until the counter is back to zero
	return balance
}

// expectedBalance is what the account SHOULD hold if every update is applied.
func expectedBalance(actions []action) int {
	total := startingBalance
	for _, a := range actions {
		if a.isDeposit {
			total += a.amount
		} else {
			total -= a.amount
		}
	}
	return total
}

func report(actions []action) {
	expected := expectedBalance(actions)
	fmt.Printf("  Expected final balance: %d\n", expected)
	fmt.Printf("  Actual final balance:   %d\n", balance)
	if balance == expected {
		fmt.Println("  RESULT: OK - every update was applied")
	} else {
		fmt.Printf("  RESULT: WRONG - off by %d (race condition: updates were lost)\n", balance-expected)
	}
	fmt.Println()
}

func header(title string) {
	fmt.Println("==================================================")
	fmt.Println(title)
	fmt.Println("==================================================")
}

// The two transactions required by the lab.
var labActions = []action{
	{false, 700, "Phone Transfer"},
	{false, 500, "ATM Withdrawal"},
}

// ---------------------------------------------------------------------------
// Parts 1-3
// ---------------------------------------------------------------------------

func runBasic() {
	header("PART 1 - basic withdraw (no goroutines)")
	useMutex = false
	balance = startingBalance
	fmt.Printf("  Starting balance: %d\n", balance)
	withdraw(700, "Phone Transfer")
	withdraw(500, "ATM Withdrawal")
	fmt.Println("  (called one after the other, so the result is always right)")
	report(labActions)
}

func runRace() {
	header("PART 2 - goroutines WITHOUT a mutex (race condition)")
	fmt.Printf("  Starting balance: %d\n", startingBalance)
	runAll(labActions, false)
	report(labActions)
}

func runMutex() {
	header("PART 3 - goroutines WITH sync.Mutex + sync.WaitGroup")
	fmt.Printf("  Starting balance: %d\n", startingBalance)
	runAll(labActions, true)
	report(labActions)
}

// ---------------------------------------------------------------------------
// Part 4: channels (double-entry model)
// ---------------------------------------------------------------------------

// Transaction is the request that travels through the channel.
type Transaction struct {
	Amount     int
	Source     string
	CustomerID int
}

// processor is the ONLY goroutine that touches the two balances, so there is
// nothing to race on. Double-entry: money leaves the customer and arrives at
// the bank, so customer + bank always equals the starting total.
func processor(requests <-chan Transaction, done chan<- struct{}) {
	customerBalance := startingBalance
	bankBalance := 0

	// range ends when the channel is closed and drained
	for t := range requests {
		time.Sleep(processingDelay)
		customerBalance -= t.Amount
		bankBalance += t.Amount
		fmt.Printf("  Confirmed: customer %d, %-18s %5d | customer balance %5d | bank balance %5d\n",
			t.CustomerID, t.Source, t.Amount, customerBalance, bankBalance)
	}

	fmt.Printf("  Ledger check: customer %d + bank %d = %d (started with %d)\n",
		customerBalance, bankBalance, customerBalance+bankBalance, startingBalance)
	done <- struct{}{}
}

func runChannel() {
	header("PART 4 - channel + single processor goroutine (double-entry)")
	fmt.Printf("  Starting: customer %d, bank 0\n", startingBalance)

	requests := make(chan Transaction) // unbuffered: sender waits for the processor
	done := make(chan struct{})
	go processor(requests, done)

	txns := []Transaction{
		{700, "Phone Transfer", 1},
		{500, "ATM Withdrawal", 1},
	}

	var wg sync.WaitGroup
	for _, t := range txns {
		wg.Add(1)
		go func(t Transaction) { // each transaction is its own goroutine
			defer wg.Done()
			requests <- t // send the request to the processor
		}(t)
	}

	wg.Wait()       // all requests have been handed over
	close(requests) // no more requests: lets the processor's range loop end
	<-done          // wait until the processor has printed its last line
	fmt.Println()
}

// ---------------------------------------------------------------------------
// Bonus: deposit + more transactions, with and without the mutex
// ---------------------------------------------------------------------------

func runBonus() {
	header("BONUS - four transactions (withdrawals + a deposit)")
	actions := []action{
		{false, 700, "Phone Transfer"},
		{false, 500, "ATM Withdrawal"},
		{false, 150, "Online Purchase"},
		{true, 1000, "Salary Deposit"},
	}

	fmt.Printf("\n  --- WITHOUT mutex (starting balance %d) ---\n", startingBalance)
	runAll(actions, false)
	report(actions)

	fmt.Printf("  --- WITH mutex (starting balance %d) ---\n", startingBalance)
	runAll(actions, true)
	report(actions)
}

// ---------------------------------------------------------------------------
// Stress test: the race without any sleep
// ---------------------------------------------------------------------------

func runStress() {
	header("STRESS - 100 goroutines x 1000 increments, no sleep")
	const workers = 100
	const perWorker = 1000
	expected := workers * perWorker

	for _, locked := range []bool{false, true} {
		counter := 0
		var lock sync.Mutex
		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < perWorker; j++ {
					if locked {
						lock.Lock()
					}
					counter++ // read-modify-write on shared memory
					if locked {
						lock.Unlock()
					}
				}
			}()
		}
		wg.Wait()

		label := "WITHOUT mutex"
		if locked {
			label = "WITH mutex   "
		}
		status := "OK"
		if counter != expected {
			status = fmt.Sprintf("WRONG - lost %d updates", expected-counter)
		}
		fmt.Printf("  %s expected %d, got %d  -> %s\n", label, expected, counter, status)
	}
	fmt.Println()
}

// ---------------------------------------------------------------------------

func usage() {
	fmt.Println("usage: go run bank.go [basic|race|mutex|channel|bonus|stress|all]")
	fmt.Println("       go run -race bank.go race")
}

func main() {
	part := "all"
	if len(os.Args) > 1 {
		part = os.Args[1]
	}

	switch part {
	case "basic":
		runBasic()
	case "race":
		runRace()
	case "mutex":
		runMutex()
	case "channel":
		runChannel()
	case "bonus":
		runBonus()
	case "stress":
		runStress()
	case "all":
		runBasic()
		runRace()
		runMutex()
		runChannel()
		runBonus()
		runStress()
	default:
		usage()
		os.Exit(1)
	}
}
