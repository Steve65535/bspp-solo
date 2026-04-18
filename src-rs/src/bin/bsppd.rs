use bspp::config::Config;
use bspp::decoder::ABIRegistry;
use bspp::ingest::RPCSource;
use bspp::pipeline::Orchestrator;
use bspp::state::Tracker;
use bspp::storage::DB;
use std::sync::Arc;
use std::time::Duration;
use reqwest::Client;
use tokio::signal;
use tracing::{info, error};
use url::Url;

fn mask_dsn(dsn: &str) -> String {
    match Url::parse(dsn) {
        Ok(u) => {
            if let Some(pwd) = u.password() {
                dsn.replace(&format!(":{}@", pwd), ":***@")
            } else {
                dsn.to_string()
            }
        }
        Err(_) => "***".to_string(),
    }
}

#[tokio::main]
async fn main() {
    tracing_subscriber::fmt()
        .with_target(false)
        .with_level(true)
        .init();
    
    let args: Vec<String> = std::env::args().collect();
    let cfg_path = if args.len() > 1 {
        &args[1]
    } else {
        "configs/config.json"
    };
    
    let cfg = match Config::load_from_file(cfg_path) {
        Ok(c) => c,
        Err(e) => {
            error!("Load config error: {}", e);
            std::process::exit(1);
        }
    };
    
    println!("╔══════════════════════════════════════╗");
    println!("║   BSPP - Block Stream Processing     ║");
    println!("╚══════════════════════════════════════╝");
    println!("RPC URL:  {}", cfg.rpc_url);
    println!("DB DSN:   {}", mask_dsn(&cfg.db_dsn));
    println!("Workers:  {}  Batch: {}  Start: {}", cfg.worker_count, cfg.batch_size, cfg.start_block);
    
    let http_client = Client::builder()
        .timeout(Duration::from_secs(60))
        .pool_max_idle_per_host(20)
        .build()
        .expect("Failed to create HTTP client");
    
    let db = match DB::new(&cfg.db_dsn).await {
        Ok(d) => Arc::new(d),
        Err(e) => {
            error!("Database connection error: {}", e);
            std::process::exit(1);
        }
    };
    
    if let Err(e) = db.migrate().await {
        error!("Database migration error: {}", e);
        std::process::exit(1);
    }
    info!("Database migration completed");
    
    let mut registry = ABIRegistry::new();
    if let Err(e) = registry.load_dir("configs/abis") {
        info!("Warning: load ABI dir: {}", e);
    }
    info!("ABI registry loaded: {} methods", registry.method_count());
    
    let rpc = Arc::new(RPCSource::with_client(cfg.rpc_url.clone(), http_client.clone()));
    
    let tracker = Some(Arc::new(Tracker::new(
        cfg.rpc_url.clone(),
        http_client,
        db.clone(),
    )));
    
    let registry_arc = Some(Arc::new(registry));
    
    let orch = Orchestrator::new(
        rpc,
        db.clone(),
        tracker,
        registry_arc,
        &cfg,
    );
    
    info!("Starting pipeline...");
    
    let start_block = cfg.start_block;
    
    tokio::select! {
        result = orch.run(start_block) => {
            match result {
                Ok(_) => info!("Pipeline completed successfully"),
                Err(e) => {
                    error!("Pipeline error: {}", e);
                    std::process::exit(1);
                }
            }
        }
        _ = signal::ctrl_c() => {
            info!("Received shutdown signal, stopping pipeline...");
        }
    }
    
    db.close().await;
    info!("Pipeline stopped gracefully");
}
