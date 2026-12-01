package main

import (
	"errors"
	"flag"
	"fmt"
	"runtime"

	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
	"shiva.ddns.net/aerona-bot/archivum/internal/launch"
	"shiva.ddns.net/aerona-bot/archivum/internal/proc"
)

// Hooks the tests replace: where to detect, how to start, how to check the
// game. The real ones look at this machine.
var (
	launchEnv   = func() launch.Env { return launch.SystemEnv(runtime.GOOS) }
	launchStart = launch.Start
)

// launcherCmd returns the command that opens inst's launcher: the user's own
// command if set (source ""), else the detected one (source = the file it
// was found in).
func launcherCmd(inst gameinstall.Install) (cmd []string, source string, err error) {
	if len(inst.Launcher) > 0 {
		return inst.Launcher, "", nil
	}
	f, err := launch.Detect(inst.Exe, launchEnv())
	if err != nil {
		return nil, "", err
	}
	return f.Cmd, f.Source, nil
}

// launcher shows, sets, resets or starts the command that opens the game's
// launcher (Battle.net through Lutris on Linux, Battle.net.exe on Windows).
func (a *app) launcher(args []string) error {
	fs := flag.NewFlagSet("launcher", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	set := fs.String("set", "", "use this command instead of the detected one")
	auto := fs.Bool("auto", false, "forget your own command, detect again")
	start := fs.Bool("start", false, "run the command (opens Battle.net)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 || (*set != "" && *auto) {
		return errors.New(`usage: archivum launcher [-g game] [--set "command" | --auto] [--start]`)
	}
	inst, err := a.cfg.Find(*game)
	if err != nil {
		return err
	}
	if *set != "" || *auto {
		var cmd []string
		if *set != "" {
			if cmd, err = launch.Split(*set); err != nil {
				return err
			}
			if len(cmd) == 0 {
				return errors.New("empty launcher command")
			}
		}
		inst.Launcher = cmd
		a.cfg.Upsert(inst)
		if err := a.cfg.Save(); err != nil {
			return err
		}
	}
	cmd, source, err := launcherCmd(inst)
	if err != nil {
		return err
	}
	if source == "" {
		source = "set by you (archivum launcher --set)"
	} else {
		source = "detected: " + source
	}
	a.printf("Launcher for %q:\n  command: %s\n  source:  %s\n", inst.Name, launch.Join(cmd), source)
	if !*start {
		return nil
	}
	if running, pid, _ := proc.Running(inst.Exe); running {
		return fmt.Errorf("the game is already running (pid %d)", pid)
	}
	if err := launchStart(cmd); err != nil {
		return fmt.Errorf("start %s: %w", cmd[0], err)
	}
	a.println("Started. Battle.net opens; press Play there.")
	return nil
}
