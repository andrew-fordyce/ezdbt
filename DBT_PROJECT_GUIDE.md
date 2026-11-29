# Example dbt_project.yml for ezdbt

This example shows a typical dbt_project.yml configuration that works well with ezdbt.

## Minimal Configuration

```yaml
name: 'my_project'
version: '1.0.0'
config-version: 2

profile: 'my_project'

model-paths: ["models"]
test-paths: ["tests"]
seed-paths: ["seeds"]
macro-paths: ["macros"]
snapshot-paths: ["snapshots"]
target-path: "target"
clean-targets:
  - "target"
  - "dbt_packages"
```

## Advanced Configuration with Multiple Model Paths

If your project has models organized by domain:

```yaml
name: 'my_project'
version: '1.0.0'
config-version: 2

profile: 'my_project'

model-paths:
  - models/marts
  - models/intermediate
  - models/staging

test-paths: ["tests"]
seed-paths: ["seeds"]
macro-paths: ["macros"]
snapshot-paths: ["snapshots"]
target-path: "target"
clean-targets:
  - "target"
  - "dbt_packages"
```

## How ezdbt Uses This

### Model Path Discovery

ezdbt reads the `model-paths` configuration:

```go
// From common.go
modelPaths := []string{"models"}  // default

// If dbt_project.yml has model-paths, it reads them:
// model-paths: ["models/marts", "models/intermediate"]
// Then ezdbt searches both directories
```

### File Discovery

ezdbt scans all directories in `model-paths` for:
- Files ending in `.sql`
- Files ending in `.py`

Each file is treated as a potential dbt model.

### Project Root Detection

ezdbt identifies the project root by:
1. Looking for `dbt_project.yml` in current directory
2. Searching parent directories upward
3. Checking git repository root if inside a git repo

This means you can run `ezdbt run` from any subdirectory of your project.

## Example Project Structure

```
my_dbt_project/
├── dbt_project.yml          ← ezdbt finds this
├── profiles.yml             ← dbt configuration
├── models/
│   ├── staging/
│   │   ├── stg_customers.sql
│   │   ├── stg_orders.sql
│   │   └── stg_payments.sql
│   ├── intermediate/
│   │   ├── int_customer_lifetime_value.sql
│   │   └── int_customer_orders.sql
│   └── marts/
│       ├── dim_customers.sql
│       ├── fct_orders.sql
│       └── fct_payments.sql
├── tests/
│   ├── staging/
│   │   └── test_stg_customers.yml
│   └── marts/
│       └── test_fct_orders.yml
├── macros/
│   ├── generate_alias_name.sql
│   └── get_date_spine.sql
└── seeds/
    ├── lookup_values.csv
    └── reference_data.csv
```

## Running ezdbt with This Structure

```bash
# From project root
ezdbt run

# Output:
# Using dbt project: /path/to/my_dbt_project (current directory or parent)
# Found 8 model(s)
#
# ID  Model                        Directory
# --- -------- ---- -------- ------- ---------------------
# 1   stg_customers                models/staging
# 2   stg_orders                   models/staging
# 3   stg_payments                 models/staging
# 4   int_customer_lifetime_value  models/intermediate
# 5   int_customer_orders          models/intermediate
# 6   dim_customers                models/marts
# 7   fct_orders                   models/marts
# 8   fct_payments                 models/marts
```

Then you can:
- Select all staging models: `1-3`
- Select all marts: `6-8`
- Run everything except intermediate: `1-3 6-8`
- Run all: `a`

## profiles.yml

ezdbt also looks for `profiles.yml` in:
1. `DBT_PROFILES_DIR` environment variable
2. Current directory
3. `~/.dbt/profiles.yml`
4. dbt project root directory

Example `profiles.yml`:

```yaml
my_project:
  target: dev
  outputs:
    dev:
      type: snowflake
      account: xy12345.us-east-1
      user: my_user
      password: "{{ env_var('SNOWFLAKE_PASSWORD') }}"
      role: TRANSFORM_DEV
      database: ANALYTICS_DEV
      schema: DBT_DEV
      threads: 4
      client_session_keep_alive: false
    prod:
      type: snowflake
      account: xy12345.us-east-1
      user: my_user
      password: "{{ env_var('SNOWFLAKE_PASSWORD') }}"
      role: TRANSFORM_PROD
      database: ANALYTICS_PROD
      schema: DBT
      threads: 8
      client_session_keep_alive: false
```

## Tips for ezdbt Users

### 1. Naming Conventions

Use consistent naming so the interactive table is easy to scan:

```
✓ Good:
  stg_customers.sql
  int_customer_orders.sql
  fct_orders.sql
  
✗ Avoid:
  customer_staging.sql
  final_orders_table.sql
  tmp_calculations.sql
```

### 2. Organize by Layer

Put models in subdirectories by their layer:

```
models/
├── staging/      # Raw data transformations
├── intermediate/ # Cross-layer business logic
└── marts/        # Final business-ready tables
```

This makes selection intuitive (e.g., "all staging models" = IDs 1-5).

### 3. Use dbt_project.yml

Always ensure your `model-paths` configuration is accurate.

ezdbt can't find models if the paths don't match.

### 4. Test After Selection

Use `ezdbt run` with the 'l' option to list models with `dbt ls` before committing:

```bash
ezdbt run
# Select: 1-5
# Press 'l' to list first
# Review which models will run
# Press 'y' to actually run them
```

## Environment Setup

Before running ezdbt:

```bash
# Windows
# Activate virtual environment
.venv\Scripts\activate

# Or set project directory
set DBT_PROJECT_DIR=C:\path\to\project

# Then run
ezdbt run

---

# Linux/macOS
# Activate virtual environment
source .venv/bin/activate

# Or set project directory
export DBT_PROJECT_DIR=/path/to/project

# Then run
ezdbt run
```

## Troubleshooting Configuration

### Issue: "Could not find dbt_project.yml"

**Cause:** ezdbt can't locate the file

**Solution:**
```bash
# Check you're in the right directory
pwd  # (or cd on Windows)

# Or explicitly set it
export DBT_PROJECT_DIR=/correct/path
ezdbt run
```

### Issue: "No models found"

**Cause:** Models not in configured paths

**Solution:**
1. Check `model-paths` in dbt_project.yml
2. Verify models are `.sql` or `.py` files
3. Run `dbt debug` to verify dbt configuration

### Issue: Different number of models than expected

**Cause:** ezdbt found models in multiple `model-paths` directories

**Solution:**
Check all directories listed in `model-paths`:
```yaml
model-paths:
  - models        # ezdbt scans here
  - models/labs   # and here
  - models/legacy # and here too
```

If you don't want ezdbt to find certain directories, remove them from `model-paths`.
