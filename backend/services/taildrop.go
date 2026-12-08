package services

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cattail/backend/types"

	"github.com/dgrr/tl"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/feature/taildrop"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

func (tailSvc *tailScaleService) UploadFile(dnsName string) error {
	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return fmt.Errorf("get status: %w", err)
	}
	peers := status.Peers()
	i := tl.SearchFn(peers, func(nodeKey key.NodePublic) bool {
		return status.Peer[nodeKey].DNSName == dnsName
	})
	if i == -1 {
		return fmt.Errorf("peer %q not found", dnsName)
	}

	home, _ := os.UserHomeDir()
	paths, err := tailSvc.app.Dialog.OpenFile().SetDirectory(home).CanChooseFiles(true).CanChooseDirectories(true).AttachToWindow(tailSvc.window).PromptForMultipleSelection()
	if err != nil {
		return fmt.Errorf("select files: %w", err)
	}
	var sendErrors []error
	for _, path := range paths {
		if err := tailSvc.sendPath(status.Peer[peers[i]].ID, path); err != nil {
			Notify("Could not send %s: %s", filepath.Base(path), err)
			sendErrors = append(sendErrors, err)
			continue
		}
		Notify("File %s sent to %s", filepath.Base(path), dnsName)
	}
	return errors.Join(sendErrors...)
}

func (tailSvc *tailScaleService) sendPath(peerID tailcfg.StableNodeID, path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", filepath.Base(path), err)
	}
	if !info.IsDir() {
		file, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("open %s: %w", info.Name(), err)
		}
		defer file.Close()
		return tailSvc.client.PushFile(tailSvc.ctx, peerID, info.Size(), info.Name(), file)
	}

	r, w := io.Pipe()
	go func() {
		w.CloseWithError(tarDirectory(path, w))
	}()
	defer r.Close()
	return tailSvc.client.PushFile(tailSvc.ctx, peerID, -1, info.Name()+".tar", r)
}

func tarDirectory(dir string, dst io.Writer) error {
	dir = filepath.Clean(dir)
	tw := tar.NewWriter(dst)
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(filepath.Dir(dir), path)
		if err != nil {
			return err
		}
		link := ""
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		}
		header, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		if info.IsDir() {
			header.Name += "/"
		}
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(tw, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		_ = tw.Close()
		return err
	}
	return tw.Close()
}

func (tailSvc *tailScaleService) AcceptFile(profileID, filename string) error {
	home, _ := os.UserHomeDir()
	dir, err := tailSvc.app.Dialog.OpenFile().SetDirectory(home).CanChooseFiles(false).CanChooseDirectories(true).AttachToWindow(tailSvc.window).PromptForSingleSelection()
	if err != nil {
		return fmt.Errorf("select destination: %w", err)
	}
	if _, ok := waitingFilePath(dir, filename); !ok {
		return nil
	}
	path, err := tailSvc.receiveFile(profileID, dir, filename, false)
	if err != nil {
		return err
	}
	Notify("Downloaded %s to %s", filename, path)
	return nil
}

func (tailSvc *tailScaleService) SelectDirectory() (string, error) {
	dir := Preferences().pref.GetPreferences().General.TaildropDirectory
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	return tailSvc.app.Dialog.OpenFile().SetDirectory(dir).CanChooseFiles(false).CanChooseDirectories(true).AttachToWindow(tailSvc.window).PromptForSingleSelection()
}

func (tailSvc *tailScaleService) receiveFile(profileID, dir, filename string, unique bool) (string, error) {
	if err := tailSvc.checkProfile(profileID); err != nil {
		return "", err
	}
	r, size, err := tailSvc.client.GetWaitingFile(tailSvc.ctx, filename)
	if err != nil {
		return "", fmt.Errorf("get waiting file: %w", err)
	}
	defer r.Close()

	return saveAndDeleteWaitingFile(func() (string, error) {
		var path string
		if unique {
			path, err = saveWaitingFileUnique(dir, filename, r, size)
		} else {
			path, err = saveWaitingFile(dir, filename, r, size)
		}
		if err != nil {
			return path, fmt.Errorf("save waiting file: %w", err)
		}
		return path, nil
	}, func() error {
		return tailSvc.checkProfile(profileID)
	}, func() error {
		return tailSvc.deleteWaitingFile(profileID, filename)
	})
}

func saveAndDeleteWaitingFile(save func() (string, error), validate, remove func() error) (string, error) {
	path, err := save()
	if err != nil {
		return path, err
	}
	if err := validate(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, remove()
}

func (tailSvc *tailScaleService) RemoveFile(profileID, filename string) error {
	return tailSvc.deleteWaitingFile(profileID, filename)
}

func (tailSvc *tailScaleService) deleteWaitingFile(profileID, filename string) error {
	if err := tailSvc.checkProfile(profileID); err != nil {
		return err
	}
	if err := tailSvc.client.DeleteWaitingFile(tailSvc.ctx, filename); err != nil {
		return fmt.Errorf("remove waiting file: %w", err)
	}
	select {
	case tailSvc.fileMod <- struct{}{}:
	default:
	}
	return nil
}

func (tailSvc *tailScaleService) profileID() (string, error) {
	profile, _, err := tailSvc.client.ProfileStatus(tailSvc.ctx)
	if err != nil {
		return "", fmt.Errorf("get current profile: %w", err)
	}
	return string(profile.ID), nil
}

func (tailSvc *tailScaleService) checkProfile(expected string) error {
	current, err := tailSvc.profileID()
	if err != nil {
		return err
	}
	return requireProfile(expected, current)
}

func requireProfile(expected, current string) error {
	if expected == "" || expected != current {
		return fmt.Errorf("taildrop file belongs to another profile")
	}
	return nil
}

func waitingFilePath(dir, filename string) (string, bool) {
	if dir == "" {
		return "", false
	}
	name := filepath.Base(filename)
	if name == "." || name == string(filepath.Separator) {
		return "", false
	}
	return filepath.Join(dir, name), true
}

func uniqueWaitingFilePath(dir, filename string) (string, error) {
	path, ok := waitingFilePath(dir, filename)
	if !ok {
		return "", fmt.Errorf("invalid destination or filename")
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 0; ; i++ {
		candidate := path
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		_, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
}

func saveWaitingFileUnique(dir, filename string, r io.Reader, size int64) (string, error) {
	path, err := uniqueWaitingFilePath(dir, filename)
	if err != nil {
		return "", err
	}
	return saveWaitingFilePath(path, r, size)
}

func saveWaitingFile(dir, filename string, r io.Reader, size int64) (string, error) {
	path, ok := waitingFilePath(dir, filename)
	if !ok {
		return "", nil
	}
	return saveWaitingFilePath(path, r, size)
}

func saveWaitingFilePath(path string, r io.Reader, size int64) (result string, err error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return path, err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	_, err = io.CopyN(file, r, size)
	return path, err
}

func (tailSvc *tailScaleService) Files() ([]types.File, error) {
	profileID, err := tailSvc.profileID()
	if err != nil {
		return nil, err
	}
	files, err := tailSvc.client.AwaitWaitingFiles(tailSvc.ctx, time.Second)
	if err != nil {
		if strings.Contains(err.Error(), taildrop.ErrNoTaildrop.Error()) || tailSvc.ctx.Err() != nil {
			return nil, nil
		}
		return nil, fmt.Errorf("get waiting files: %w", err)
	}
	if err := tailSvc.checkProfile(profileID); err != nil {
		return nil, err
	}
	return tl.Map(files, func(file apitype.WaitingFile) types.File {
		return types.File{Name: file.Name, Size: file.Size, ProfileID: profileID}
	}), nil
}

func (tailSvc *tailScaleService) watchFiles() {
	seen := map[string]bool{}
	for {
		select {
		case <-time.After(10 * time.Second):
		case <-tailSvc.fileMod:
		case <-tailSvc.ctx.Done():
			return
		}
		files, err := tailSvc.Files()
		if err != nil {
			log.Println(err)
			continue
		}
		current := make(map[string]bool, len(files))
		autoSaveDir := Preferences().pref.GetPreferences().General.TaildropDirectory
		for _, file := range files {
			key := strings.Join([]string{autoSaveDir, file.ProfileID, file.Name, fmt.Sprint(file.Size)}, "\x00")
			current[key] = true
			if seen[key] {
				continue
			}
			if autoSaveDir == "" {
				Notify("File %s available", file.Name)
				continue
			}
			path, err := tailSvc.receiveFile(file.ProfileID, autoSaveDir, file.Name, true)
			if err != nil {
				Notify("Could not auto-save %s: %s", file.Name, err)
				continue
			}
			Notify("Downloaded %s to %s", file.Name, path)
		}
		changed := !maps.Equal(seen, current)
		seen = current
		if changed {
			tailSvc.app.Event.Emit("update_files")
		}
	}
}
