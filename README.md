# Bounty Board

A terminal **Bounty Board** built in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), and local SQLite (`modernc.org/sqlite`).

Turn your tasks into bounties, bank playtime minutes when you claim them, and tick down a live reward timer while you take a break or play games.

## Reward Formula

$$\text{Reward Minutes} = \text{Base Constant} \times \text{Difficulty Multiplier} \times \text{Estimated Minutes}$$

Defaults (configurable inside the app via `S` or `,`):
- **Base Constant:** `1.0`
- **Easy:** `0.5×`
- **Medium:** `1.0×`
- **Hard:** `1.5×`

## Features

- **Local SQLite storage** with zero background servers or open ports (`$XDG_DATA_HOME/bounty-board/bounty.db` or `~/.local/share/bounty-board/bounty.db`).
- **Live start/pause playtime timer** (`Space` or `p`) that saves remaining banked seconds on pause, every 5 ticks, and on exit.
- **Terminal bell & desktop notifications** (`notify-send`) when the timer hits `00:00`.
- **Repeatable / daily bounties** that award minutes and increment completion counts without archiving off the board.
- **Tags, priorities (`Low` / `Med` / `High` / `Urgent`), optional due dates (`YYYY-MM-DD`), notes, live search/filter (`/`), and sorting (`s`)**.
- **Reward Log** (`[3]`) tracking every completed bounty and total earned vs. spent time.

## Quick Start

```bash
go build -o bounty-board .
./bounty-board
```

Optional flags:
- `--db <path>`: use a custom SQLite database file
- `--db-path`: print the default database path and exit

## Keybindings

| Key | Action |
| --- | --- |
| `n` / `a` | Quick-add a bounty (title, est. time, difficulty, priority) |
| `N` | Post a detailed bounty (with tags, due date, repeatable, notes) |
| `→` / `l` | Move into right pane to edit any bounty property inline |
| `←` / `h` | Return from right pane back to the bounty list |
| `e` | Open full edit modal for selected bounty |
| `d` / `Enter` | Mark selected bounty done & bank reward minutes |
| `r` | Reopen completed bounty (undoes reward log entry & bank credit) |
| `x` | Delete selected bounty or Reward Log entry (with confirmation) |
| `Space` / `p` | Start or pause the banked playtime timer |
| `1` / `2` / `3` | Switch between Open, Completed, and Reward Log |
| `/` | Open central search & filter window (`Esc` clears) |
| `s` | Cycle sort order (including inverse directions for every criterion) |
| `S` / `,` | Open Settings (Use Terminal Colors, Coding Theme, Formula & Notifications) |
| `↑↓` / `j k` | Move cursor (wraps top ↔ bottom) |
| `?` | Toggle help overlay |
| `q` / `Ctrl+C` | Save timer state and quit |
