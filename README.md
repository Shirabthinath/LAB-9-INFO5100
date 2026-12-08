# Lab 9 - Multi-threading with Go

**Course:** INFO5100 - Application Engineering and Development
**Student:** Shirabthinath Shivaji (NUID 003106986)

A small bank-account program (`bank.go`) that shows what happens when several goroutines update the same balance, and how to fix it with a mutex or with channels.

## How to run

```bash
go version                      # confirm Go is installed
go run bank.go basic            # Part 1: plain withdraw, no goroutines
go run bank.go race             # Part 2: goroutines, NO protection  -> wrong balance
go run bank.go mutex            # Part 3: goroutines + Mutex + WaitGroup -> correct balance
go run bank.go channel          # Part 4: channel + one processor goroutine (double-entry)
go run bank.go bonus            # Bonus: deposit + 4 transactions, without and with mutex
go run bank.go stress           # Extra: 100 goroutines x 1000 increments, no sleep
go run bank.go                  # runs everything in order

go run -race bank.go race       # Go race detector reports the data race
go run -race bank.go mutex      # ...and stays silent on the fixed version
```

## What each part does

| Mode | What happens | Result (start balance 2000) |
|---|---|---|
| `basic` | `withdraw(700)` then `withdraw(500)` one after the other | 800 (correct) |
| `race` | Phone Transfer (700) and ATM Withdrawal (500) run as goroutines with no lock | 1300 or 1500 (wrong, never 800) |
| `mutex` | Same goroutines, `withdraw` wrapped in `mu.Lock()` / `mu.Unlock()`; `WaitGroup` waits for both | 800 (correct) |
| `channel` | Each transaction goroutine sends a `Transaction{Amount, Source, CustomerID}` into a channel; one processor goroutine applies it | customer 800, bank 1200, total 2000 |
| `bonus` | Adds `deposit()`, an Online Purchase (150) and a Salary Deposit (1000) | expected 1650; only the mutex run reaches it |
| `stress` | Many goroutines increment one counter with no sleep | without mutex: less than 100000; with mutex: exactly 100000 |

## Why the race happens

`withdraw` is three steps: **read** the balance, **compute** the new value, **write** it back. A `time.Sleep` sits between the read and the write to imitate a fraud check or a network call. Both goroutines read 2000 before either one writes, so:

- Phone Transfer computes 2000 - 700 = 1300
- ATM Withdrawal computes 2000 - 500 = 1500
- Whichever writes last wins, and the other withdrawal is lost.

The final balance is 1300 or 1500 depending on scheduling, but never the correct 800. Without the sleep the window is tiny, so the bug appears rarely; that is why it is dangerous in real programs. `bank.go stress` removes the sleep and still loses updates because there are so many goroutines.

## How each fix works

- **`sync.Mutex`**: only one goroutine can hold the lock, so the read-compute-write sequence runs as one unit. The second goroutine waits and then reads the already-updated balance.
- **`sync.WaitGroup`**: `Add(1)` before starting a goroutine, `Done()` when it finishes, `Wait()` in `main`. It only makes `main` wait. It does **not** protect the balance - that is the mutex's job. (Without it `main` can exit before the goroutines print anything.)
- **Channels**: instead of sharing the balance, goroutines send requests to one processor goroutine that is the only one touching `customerBalance` and `bankBalance`. No sharing means no race. Double-entry: every amount leaves the customer and arrives at the bank, so `customer + bank` always equals the starting 2000.

## Race detector

`go run -race bank.go race` prints `WARNING: DATA RACE` with the line that wrote `balance` and the line in the other goroutine that read it. `go run -race bank.go mutex` and `go run -race bank.go channel` print no warning.

## Screenshots

All screenshots are in the `screenshots/` folder as separate image files:

| File | Shows |
|---|---|
| `1_race_condition.png` | `go run bank.go race` - incorrect final balance |
| `2_mutex_correct.png` | `go run bank.go mutex` - correct final balance 800 |
| `3_channel.png` | `go run bank.go channel` - confirmations and ledger check |
| `4_bonus_without_and_with_mutex.png` | `go run bank.go bonus` - 1650 only with the mutex |
| `5_race_detector.png` | `go run -race bank.go race` - the race detector could not run on my machine (needs cgo and a C compiler) |
| `6_stress.png` | `go run bank.go stress` - lost updates without a mutex |

## Observations from my runs

All runs were on Windows with Go 1.27.4 (`go version go1.27.4 windows/amd64`).

- **Race (Part 2):** without the mutex the final balance was 1500 instead of 800. Both goroutines read 2000 before either wrote, so the ATM withdrawal (500) overwrote the Phone Transfer (700). The last line printed is not always the final balance, because the goroutines print in a different order than they write; the "Actual final balance" line is the one to trust.
- **Mutex (Part 3):** with `sync.Mutex` and `sync.WaitGroup` the final balance was 800 (ATM wrote 1500 first, then Phone Transfer read that updated value and wrote 800). The lock makes the read-compute-write sequence run as one unit.
- **Channel (Part 4):** one processor goroutine handled both requests, ending with customer 800 and bank 1200 (total 2000). The order of the two confirmations can change between runs, but the totals do not.
- **Bonus:** with four transactions (700, 500, 150 withdrawn, 1000 deposited) the expected balance is 1650. Without the mutex I got 3000, because the Salary Deposit happened to write last and overwrote the three withdrawals. With the mutex I got 1650. The wrong value changes from run to run depending on which goroutine writes last.
- **Stress:** 100 goroutines x 1000 increments with no sleep: without the mutex I got 96360 instead of 100000 (3640 updates lost); with the mutex I got exactly 100000. This shows the race is real even without the artificial delay.
- **Race detector:** `go run -race` did not run on my machine. First Go reported `-race requires cgo; enable cgo by setting CGO_ENABLED=1`. After setting `CGO_ENABLED=1` it reported `cgo: C compiler "gcc" not found`, because no C compiler is installed. The screenshot shows the first error. The wrong balances in the race, bonus and stress runs show the problem without the detector.
