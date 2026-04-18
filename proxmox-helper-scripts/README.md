# Proxmox Helper Scripts (tteck) Integration

This folder contains the two scripts required to submit **PVE2Wiki** to the famous [tteck/Proxmox](https://github.com/tteck/Proxmox) Helper Scripts repository!

## 🧪 How to Test It Yourself (Path B)

Because the famous Proxmox Helper Scripts core libraries (`build.func`) automatically expect your installation script to be hosted inside the official `tteck/Proxmox` repository, the **only reliable way to test this** is to fork tteck's repository first!

1. **Fork the Official Repo**: Fork [tteck/Proxmox](https://github.com/tteck/Proxmox) to your own GitHub account.
2. **Copy the Files**: 
   - Copy `proxmox-helper-scripts/ct/pve2wiki.sh` -> `<your-fork-of-tteck>/ct/pve2wiki.sh`
   - Copy `proxmox-helper-scripts/install/pve2wiki-install.sh` -> `<your-fork-of-tteck>/install/pve2wiki-install.sh`
3. **Update URLs**: Inside your copied `install/pve2wiki-install.sh`, change `YOUR_USERNAME` to your actual username so the script knows where to download the compiled `pve2wiki-linux-amd64` release from!
4. **Publish a Release**: Make sure you actually create a Release on GitHub for `PVE2Wiki` so there is a compiled binary ready to be downloaded.
5. **Run the Test Script on your Proxmox Host**:
   SSH into your Proxmox node and run the script *from your fork* instead of the official one:
   ```bash
   bash -c "$(wget -qLO - https://raw.githubusercontent.com/YOUR_USERNAME/Proxmox/main/ct/pve2wiki.sh)"
   ```

If the container successfully builds, boots, installs your binary, and starts the systemd service—**you are ready!**

## 🚀 How to Submit to the Official Repo

Once you have confirmed that the install script correctly creates the LXC container, downloads the release, and starts the `pve2wiki.service`, you are ready to get it officially listed!

1. Fork [tteck/Proxmox](https://github.com/tteck/Proxmox).
2. Copy `ct/pve2wiki.sh` to the `ct/` folder in your fork.
3. Copy `install/pve2wiki-install.sh` to the `install/` folder in your fork.
4. Modify tteck's main `README.md` to add a button/link for PVE2Wiki under the appropriate category.
5. Submit a Pull Request!
