## Model Catalog MCP Tools

This directory contains tools and prompts for managing DigitalOcean Model Catalog via the MCP Server. The Model Catalog provides access to AI models available on DigitalOcean's Inference platform.

---

## Tools

- **inference-model-catalog-search**  
  Search for models in the catalog. Returns model UUIDs matching the search criteria.  
  **Arguments:** `SearchQuery` (optional) - Search string. Empty returns all models.

- **inference-model-catalog-get-card**  
  Get detailed metadata for a specific model.  
  **Arguments:** `ModelUUID` (catalog ID) and/or `ModelID` (inference model name, e.g. `llama3.3-70b-instruct`); at least one is required. A name passed as `ModelUUID` is retried as a model ID if no catalog entry has that ID.

## Prompts

- **model-comparison**  
  Compare two models side-by-side with detailed metrics (pricing, parameters, capabilities, performance).  
  **Arguments:** `ModelUUID1`, `ModelUUID2` (both required)

- **search-by-task**  
  Find models matching a task with optional constraints (provider, deployment type, pricing, context window).  
  **Arguments:**  
  - `Task` (optional) - Task description (e.g., "low-latency chat")
  - `Provider` (optional) - Filter by provider (e.g., "OpenAI", "Meta")
  - `DeploymentType` (optional) - "serverless" or "dedicated"
  - `MinContextWindow` (optional) - Minimum tokens (e.g., "100000")
  - `MaxInputPrice` (optional) - Max input price per million tokens (e.g., "5.0")
  - `MaxOutputPrice` (optional) - Max output price per million tokens (e.g., "15.0")

---

## Example Usage

**Search models:**
```
Tool: inference-model-catalog-search
Args: {"SearchQuery": "llama"}
```

**Get model details:**
```
Tool: inference-model-catalog-get-card
Args: {"ModelUUID": "12345678-1234-1234-1234-123456789012"}
```

**Compare two models:**
```
Prompt: model-comparison
Args: {
  "ModelUUID1": "uuid-1",
  "ModelUUID2": "uuid-2"
}
```

**Find models for a task:**
```
Prompt: search-by-task
Args: {
  "Task": "low-latency chat",
  "Provider": "meta",
  "MaxInputPrice": "5.0"
}
```

---

## Notes

- Empty `SearchQuery` returns all available models
- All price values are per million tokens
- Context window values can be specified with or without "K" suffix (e.g., "128K" or "128000")
- Provider and deployment type matching is case-insensitive. `Provider` matches the model author (catalog `creator`, e.g. "Meta") or the hosting provider; `DeploymentType` matches any of the model's serving options (e.g. "serverless", "dedicated")
- Search and search-by-task read at most 1000 catalog entries; search-by-task filters the catalog list directly and does not fetch a card per model
- The V2 catalog has no agreement or benchmark score, so those fields are no longer returned
- A valid DigitalOcean API token is required
