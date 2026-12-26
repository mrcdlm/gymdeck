# Absichtlich leer

Forgejo führt `.github/workflows` nur aus, wenn es `.forgejo/workflows` nicht gibt. Tests und Image-Bau laufen auf
GitHub, nachdem der Mirror den Stand übertragen hat. Dieses Verzeichnis verhindert, dass Forgejo sie zusätzlich startet.
