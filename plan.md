# **Piano di Sviluppo: PVE2Wiki**

## **1\. Architettura di Sistema**

Il sistema sarà diviso in due macro-componenti:

* **Backend (Go):** Gestirà il demone di polling, la comunicazione con le API di Proxmox, il motore di templating (text/template), il database locale (SQLite) per lo state-tracking/storico, il motore di "Diffing" e le API REST.  
* **Frontend (Vite \+ React/Vue):** Una SPA (Single Page Application) per la configurazione. Integrerà un sistema di **Autenticazione Opzionale** (attivabile da chi espone il tool su reti non sicure).

## **2\. Motore di Diffing, State Tracking e Storico (Database)**

Il database SQLite agirà da "memoria".

### **Tabelle Database Proposte:**

* settings: Configurazioni generali (URL PVE, Token, Auth Tool, Intervallo cron).  
  * Campi per Auth: auth\_enabled (Boolean), admin\_username, admin\_password\_hash.  
* pve\_entities (VM/LXC/Nodi):  
  * vmid / id (String, Primary Key)  
  * type (String: "lxc", "qemu", "node")  
  * name (String)  
  * last\_config (JSON): L'intera configurazione salvata.  
  * wiki\_page\_id (String): ID o path della pagina sulla wiki.  
  * status (String)  
* storage\_history:  
  * id (Auto-increment), node, storage\_name, timestamp, total\_bytes, used\_bytes.  
  * **content\_types** (String): Es. "images, rootdir, vztmpl" (cosa contiene lo storage).  
* health\_history (Tracciamento salute Cluster, Ceph e Dischi Fisici):  
  * id (Auto-increment)  
  * component (String: "ceph", "corosync", "node", "disk")  
  * item\_id (String: es. "OSD.4" o "/dev/sda")  
  * timestamp (DateTime)  
  * status (String: es. "HEALTH\_OK", "SMART\_FAILED", "PASSED")  
  * details (JSON): Dettagli estesi.

## **3\. Endpoints API di Origine e Destinazione**

### **3.1 Lettura Dati: API REST Proxmox VE**

Il backend in Go effettuerà il polling di questi endpoint specifici usando un API Token (es. PVEAPIToken=USER@REALM\!TOKENID=UUID):

* **Cluster & Nodi:**  
  * GET /api2/json/cluster/status (Salute cluster e lista nodi)  
  * GET /api2/json/cluster/ceph/status (Salute globale di Ceph)  
* **Macchine Virtuali e Container:**  
  * GET /api2/json/nodes/{node}/qemu (Lista VM)  
  * GET /api2/json/nodes/{node}/qemu/{vmid}/config (Configurazione dettagliata VM per il Diff)  
  * GET /api2/json/nodes/{node}/lxc (Lista Container)  
  * GET /api2/json/nodes/{node}/lxc/{vmid}/config (Configurazione dettagliata LXC)  
* **Storage e Dischi Fisici:**  
  * GET /api2/json/nodes/{node}/storage (Lista datastore, capienza, spazio usato e tipologia di contenuti es. iso, backup, images)  
  * GET /api2/json/nodes/{node}/disks/list (Lista dischi fisici, partizioni, usura e **stato SMART** per capire se un disco sta per fallire).

### **3.2 Scrittura Dati: API GraphQL Wiki.js**

Il provider per Wiki.js userà l'endpoint GraphQL /graphql inviando le seguenti mutazioni:

* **Autenticazione/Test:** Query site o users per verificare che il Token sia valido.  
* **Creazione (CreatePage):** Mutation pages.create(path, title, content, description, editor: "markdown", isPublished: true)  
* **Lettura (ReadPage):** Query pages.single(id) per recuperare il markdown attuale.  
* **Aggiornamento (UpdatePage):** Mutation pages.update(id, content)  
* **Spostamento/Cancellazione (MovePage):** Mutation pages.move(id, destinationPath)

## **4\. Motore di Templating e Variabili**

### **Variabili a disposizione (Modello Dati)**

* **Storage e Dischi (Nuove):** {{.StorageName}}, {{.ContentTypes}} (es. "Immagini VM, Template, Backup"), {{.DiskDevice}} (es. /dev/nvme0n1), {{.DiskType}} (SSD/HDD), {{.SMARTStatus}} (PASSED/FAILED).  
* **Salute Dischi (Diff/History):** Quando un disco passa da SMART OK a SMART FAILED, viene accodato all'history e mostrato nella wiki.

## **5\. Struttura del Frontend (Pagine e UI)**

L'interfaccia Vite sarà divisa in 3 sezioni principali. Di seguito la struttura e come comunicheranno col Backend.

### **Pagina 1: Dashboard (/)**

Il centro di controllo operativo.

* **Metriche / Counter:** 4 card in alto che mostrano Numero Nodi, VM, LXC, e Volumi/Storage.  
  * *Popolamento:* GET /api/status  
* **Salute Globale (Health):** Un banner colorato (Verde/Giallo/Rosso) che riassume lo stato del cluster, di Ceph e segnala se ci sono dischi fisici con allarmi SMART attivi.  
* **Azione:** Pulsante gigante "Forza Sincronizzazione Ora".  
  * *Chiamata:* POST /api/sync/trigger  
* **Terminale Log:** Una finestra nera "stile terminale" che mostra in tempo reale cosa sta facendo il demone (es. "Aggiornamento pagina wiki per VM 104...", "Rilevata modifica RAM su VM 200...").  
  * *Popolamento:* Polling su GET /api/logs o connessione WebSocket.

### **Pagina 2: Impostazioni & Test (/settings)**

Dove si configurano le connessioni ai due sistemi.

* **Form Proxmox:** URL (https://...:8006), Token ID, Secret.  
  * **Pulsante "Test Connessione PVE":**  
    * *Chiamata:* POST /api/test/proxmox (Il backend fa una chimata veloce a /api2/json/version e restituisce Successo/Errore al frontend).  
* **Form Wiki:** Provider Dropdown (Wiki.js), URL GraphQL, Bearer Token, Cartella Radice (es. /infrastruttura).  
  * **Pulsante "Test Connessione Wiki":**  
    * *Chiamata:* POST /api/test/wiki (Il backend fa una query GraphQL base e risponde).  
* **Sistema (Cron):** Frequenza di aggiornamento (es. "Ogni ora", "Ogni giorno a mezzanotte", usando formato Cron).  
* **Sicurezza:** Abilitazione login e impostazione password del pannello.  
  * *Salvataggio Globale:* POST /api/config

### **Pagina 3: Editor dei Template (/templates)**

Per non dover ricompilare il Go se si vuole cambiare la formattazione.

* **Lista Template:** Selezione tra "Template VM", "Template Nodo", "Template Storage", "Template Health", "Snippet Aggiornamento".  
* **Editor Split-Screen:** A sinistra Monaco Editor (lo stesso di VSCode) per scrivere il Markdown con le variabili (es. {{.Cores}}). A destra un'anteprima live.  
  * *Chiamata:* POST /api/templates/preview (Il backend prende il template non salvato, lo idrata con i dati di una VM a caso presente nel DB e restituisce l'HTML/Markdown finale per la preview).

## **6\. Riepilogo API REST (Backend Go \-\> Frontend Vite)**

* GET /api/status \-\> Restituisce i count (VM, LXC, ecc) e l'ultimo stato noto.  
* GET /api/logs \-\> Ritorna gli ultimi N log del demone.  
* POST /api/sync/trigger \-\> Avvia la routine.  
* GET /api/config e POST /api/config \-\> Gestione impostazioni.  
* POST /api/test/proxmox \-\> Testa credenziali PVE.  
* POST /api/test/wiki \-\> Testa credenziali Wiki.  
* GET /api/templates e PUT /api/templates/{id} \-\> Gestione design delle pagine.  
* POST /api/templates/preview \-\> Live rendering per l'editor.