from app.config import Config
from app.main import create_app

if __name__ == "__main__":
    cfg = Config.load()
    app = create_app(cfg)
    app.run(host=cfg.host, port=cfg.port, threaded=True)
