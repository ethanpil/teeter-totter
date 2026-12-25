package store

import "golang.org/x/sys/windows"

// mediaFolders asks Windows, because these folders are often moved to OneDrive
// or another drive.
func mediaFolders() (music, documents string) {
	music, _ = windows.KnownFolderPath(windows.FOLDERID_Music, windows.KF_FLAG_DEFAULT)
	documents, _ = windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_DEFAULT)
	return music, documents
}
