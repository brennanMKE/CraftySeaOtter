# CryptoKit (platform:apple/cryptokit)
Ships with macOS 10.15 and later. `import CryptoKit`. Keywords: crypto, encryption, hashing.
Use when: authenticated encryption (AES.GCM, ChaChaPoly), hashing, signatures, HKDF.
Avoid when: deriving a key from a passphrase. HKDF is not meant for low-entropy input; use PBKDF2 from CommonCrypto for the key.
