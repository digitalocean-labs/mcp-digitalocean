## Droplet MCP Tools

This directory contains tools for managing DigitalOcean Droplets, Images, and Sizes via the MCP Server. All operations are exposed as tools with argument-based input—no resource URIs are used. Pagination and filtering are supported where applicable.

---

## Supported Tools

### Droplet Tools

- **droplet-create**  
  Create a new Droplet. Supports standard distribution images via `ImageID` and 1-click marketplace app images via `ImageSlug`. Exactly one of `ImageID` or `ImageSlug` must be provided.  
  **Arguments:**  
  - `Name` (string, required): Name of the Droplet  
  - `Size` (string, required): Slug of the Droplet size (e.g., `s-1vcpu-1gb`)  
  - `ImageID` (number, optional): Numeric ID of the image to use. Mutually exclusive with `ImageSlug`.  
  - `ImageSlug` (string, optional): Slug of the image to use (e.g., `ubuntu-22-04-x64`, `wordpress-20-04`). Use this for 1-click marketplace app images; slugs can be discovered via the `marketplace-1-click-list` tool. Mutually exclusive with `ImageID`.  
  - `Region` (string, required): Slug of the region (e.g., `nyc3`)  
  - `Backup` (boolean, optional, default: false): Enable backups  
  - `IPv6` (boolean, optional, default: false): Enable IPv6 networking  
  - `PrivateNetworking` (boolean, optional, default: false): Enable legacy private networking (deprecated; prefer `VPCUUID`)  
  - `Monitoring` (boolean, optional, default: false): Enable monitoring  
  - `UserData` (string, optional): Cloud-init user data script or configuration  
  - `Volumes` (array of strings, optional): Block storage volume IDs to attach to the droplet  
  - `SSHKeys` (array of strings, optional): SSH key IDs (e.g., `"12345"`) or fingerprints (e.g., `"aa:bb:..."`) to add to the droplet  
  - `Tags` (array of strings, optional): Tag names to apply to the droplet  
  - `VPCUUID` (string, optional): UUID of the VPC to create the droplet in  
  - `SubnetUUID` (string, optional): UUID of the subnet to create the droplet in  
  - `WithDropletAgent` (boolean, optional): Whether to install the DigitalOcean agent for monitoring  
  - `BackupPolicy` (object, optional): Backup policy configuration (`plan`, `weekday`, `hour`) when `Backup` is enabled  
  - `PublicNetworking` (boolean, optional): Whether to enable public networking (set to `false` for private-only droplets)  
  - `GPUPartitionMode` (string, optional): GPU partition mode (`PARTITION_MODE_SPX_NPS1` or `PARTITION_MODE_DPX_NPS2`; omit for full GPU)

- **droplet-delete**  
  Delete a Droplet.  
  **Arguments:**  
  - `ID` (number, required): ID of the Droplet to delete

- **droplet-get**  
  Get information about a specific Droplet by its ID.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID

- **droplet-list**  
  List all droplets for the user. Supports pagination.  
  **Arguments:**  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page

- **droplet-kernels**  
  Get available kernels for a Droplet.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID

- **droplet-backup-policy**  
  Get a Droplet's backup policy.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID

- **droplet-neighbors**  
  List a Droplet's neighbors (droplets on the same physical host).  
  **Arguments:**  
  - `ID` (number, required): Droplet ID

- **droplet-create-multiple**  
  Create multiple Droplets with a shared configuration. Exactly one of `ImageID` or `ImageSlug` must be provided.  
  **Arguments:**  
  - `Names` (array of strings, required): Names for the droplets  
  - `Size` (string, required): Slug of the Droplet size (e.g., `s-1vcpu-1gb`)  
  - `ImageID` (number, optional): Numeric ID of the image to use. Mutually exclusive with `ImageSlug`.  
  - `ImageSlug` (string, optional): Slug of the image to use. Mutually exclusive with `ImageID`.  
  - `Region` (string, required): Slug of the region (e.g., `nyc3`)  
  - `Backup` (boolean, optional, default: false): Enable backups  
  - `IPv6` (boolean, optional, default: false): Enable IPv6 networking  
  - `PrivateNetworking` (boolean, optional, default: false): Enable legacy private networking (deprecated; prefer `VPCUUID`)  
  - `Monitoring` (boolean, optional, default: false): Enable monitoring  
  - `UserData` (string, optional): Cloud-init user data script or configuration  
  - `SSHKeys` (array of strings, optional): SSH key IDs or fingerprints to add to the droplets  
  - `Tags` (array of strings, optional): Tag names to apply to the droplets  
  - `VPCUUID` (string, optional): UUID of the VPC to create the droplets in

- **droplet-delete-by-tag**  
  Delete every Droplet matching a tag.  
  **Arguments:**  
  - `Tag` (string, required): Tag of the droplets to delete

- **droplet-list-gpus**  
  List all droplets with GPUs. Supports pagination.  
  **Arguments:**  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page (max 200)

- **droplet-list-by-name**  
  List droplets filtered by exact name. Supports pagination.  
  **Arguments:**  
  - `Name` (string, required): Exact name to filter by  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page (max 200)

- **droplet-list-by-tag**  
  List droplets filtered by tag. Supports pagination.  
  **Arguments:**  
  - `Tag` (string, required): Tag name to filter by  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page (max 200)

- **droplet-snapshots**  
  List snapshots taken of a Droplet. Supports pagination.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page (max 200)

- **droplet-backups**  
  List backups of a Droplet. Supports pagination.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page (max 200)

- **droplet-actions-list**  
  List all actions that have been executed on a Droplet. Supports pagination.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page (max 200)

- **droplet-list-backup-policies**  
  List the backup policy currently applied to each Droplet. Supports pagination.  
  **Arguments:**  
  - `Page` (number, default: 1): Page number  
  - `PerPage` (number, default: 50): Items per page (max 200)

- **droplet-list-supported-backup-policies**  
  List the backup policies available to the account.  
  **Arguments:** none

- **droplet-list-associated-resources**  
  List the billable resources that would be destroyed if the Droplet is deleted.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID

---

### Droplet Actions Tools

- **droplet-action**  
  Get information about a specific action performed on a Droplet.  
  **Arguments:**  
  - `DropletID` (number, required): Droplet ID  
  - `ActionID` (number, required): Action ID

- **reboot-droplet**  
  Reboot a Droplet.  
  **Arguments:**  
  - `ID` (number, required): Droplet ID

---

## Example Usage

- **Create a new Droplet:**  
  Tool: `droplet-create`  
  Arguments:  
    - `Name`: `"web-1"`  
    - `Size`: `"s-1vcpu-1gb"`  
    - `ImageID`: `123456`  
    - `Region`: `"nyc3"`  
    - `Backup`: `true`  
    - `Monitoring`: `true`

- **Get a Droplet by ID:**  
  Tool: `droplet-get`  
  Arguments:  
    - `ID`: `12345`

- **Reboot a Droplet:**  
  Tool: `reboot-droplet`  
  Arguments:  
    - `ID`: `12345`

- **reset-droplet-password**  
  Reset password for a Droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID

- **rename-droplet**  
  Rename a Droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID
  - `Name` (string, required): New name

- **change-kernel-droplet**  
  Change a Droplet's kernel.  
  **Arguments:**
  - `ID` (number, required): Droplet ID
  - `KernelID` (number, required): Kernel ID

- **enable-ipv6-droplet**
- **droplet-enable-private-net**
- **enable-backups-droplet**
- **disable-backups-droplet**  
  Enable/disable features on a Droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID

#### Tag-based Bulk Actions

- **power-cycle-droplets-tag**
- **power-on-droplets-tag**
- **power-off-droplets-tag**
- **shutdown-droplets-tag**
- **enable-backups-droplets-tag**
- **disable-backups-droplets-tag**
- **snapshot-droplets-tag**
- **enable-ipv6-droplets-tag**
- **enable-private-net-droplets-tag**  
  All require:
  - `Tag` (string, required): Tag of the droplets  
    Some require:
  - `Name` (string, required): Name for the snapshot (for snapshot-by-tag)

---

### Additional Droplet Actions Tools

- **rebuild-droplet-by-slug**  
  Rebuild a droplet using an image slug.  
  **Arguments:**
  - `ID` (number, required): Droplet ID
  - `ImageSlug` (string, required): Slug of the image to rebuild from

- **power-cycle-droplet**  
  Power cycle a droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID

- **power-on-droplet**  
  Power on a droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID

- **power-off-droplet**  
  Power off a droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID

- **shutdown-droplet**  
  Shutdown a droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID

- **restore-droplet**  
  Restore a droplet from a backup/snapshot.  
  **Arguments:**
  - `ID` (number, required): Droplet ID
  - `ImageID` (number, required): ID of the backup/snapshot image

- **resize-droplet**  
  Resize a droplet. Setting `ResizeDisk` to `true` permanently increases disk size and prevents later downgrading to a smaller disk.  
  **Arguments:**
  - `ID` (number, required): Droplet ID
  - `Size` (string, required): Slug of the new size (e.g., s-1vcpu-1gb)
  - `ResizeDisk` (boolean, optional, default: false): Whether to permanently resize the disk to match the new size

- **rebuild-droplet**  
  Rebuild a droplet from an image.  
  **Arguments:**
  - `ID` (number, required): Droplet ID
  - `ImageID` (number, required): ID of the image to rebuild from

- **snapshot-droplet**  
  Take a snapshot of a droplet.  
  **Arguments:**
  - `ID` (number, required): Droplet ID
  - `Name` (string, required): Name for the snapshot

---

### Image Tools

- **image-list** List available images (snapshots, backups, distributions, applications). Supports filtering by type.
  **Arguments:**
  - `Page` (number, default: 1): Page number
  - `PerPage` (number, default: 50): Items per page
  - `Type` (string, optional): Filter by type: 'distribution', 'application', 'user' (snapshots/backups). If omitted, lists all.

- **image-get** Get a specific image by its numeric ID.
  **Arguments:**
  - `ID` (number, required): Image ID

- **image-create** Create a custom image from a URL (e.g. QCOW2, ISO).
  **Arguments:**
  - `Name` (string, required): Name of the new image
  - `Url` (string, required): URL to import the image from
  - `Region` (string, required): Region slug (e.g. nyc3)
  - `Distribution` (string, optional): Distribution name (e.g. Ubuntu)
  - `Description` (string, optional): Description of the image
  - `Tags` (array, optional): Tags to apply

- **image-update** Update an image's name, distribution, or description. At least one of `Name`, `Distribution`, or `Description` must be provided.
  **Arguments:**
  - `ID` (number, required): Image ID
  - `Name` (string, optional): New name for the image
  - `Distribution` (string, optional): Distribution name for the image (e.g., Ubuntu)
  - `Description` (string, optional): New description for the image

- **image-delete** Delete an image or snapshot.
  **Arguments:**
  - `ID` (number, required): ID of the image to delete

---

### Image Actions Tools

- **image-action-transfer** Transfer an image to another region.
  **Arguments:**
  - `ID` (number, required): ID of the image to transfer
  - `Region` (string, required): Region slug to transfer to (e.g., nyc3)

- **image-action-convert** Convert an image (backup) to a snapshot.
  **Arguments:**
  - `ID` (number, required): ID of the image to convert

- **image-action-get** Retrieve the status of an image action.
  **Arguments:**
  - `ImageID` (number, required): ID of the image
  - `ActionID` (number, required): ID of the action

---

### Size Tools

- **size-list**  
  List all available Droplet sizes. Supports pagination.  
  **Arguments:**
  - `Page` (number, default: 1): Page number
  - `PerPage` (number, default: 50): Items per page

---

## Notes

- All tools use argument-based input; do not use resource URIs.
- Pagination is supported for list endpoints via `Page` and `PerPage` arguments.
- Tag-based tools allow you to perform bulk actions on all Droplets with a given tag.
- All responses are returned in JSON format for easy parsing and integration.
- For endpoints that require an ID or tag, provide the appropriate value in your query.
