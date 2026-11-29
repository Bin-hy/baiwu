use base64::{Engine as _, engine::general_purpose::STANDARD};
use p256::ecdsa::signature::hazmat::PrehashSigner;
use p256::ecdsa::{Signature, SigningKey};
use p256::elliptic_curve::sec1::ToEncodedPoint;
use p256::{SecretKey, elliptic_curve::rand_core::OsRng};
use sha2::{Digest, Sha256};

use crate::credentials;
use crate::models::ErrorView;

const KEY_ACCOUNT: &str = "device-key";

pub struct DeviceIdentity {
    secret: SecretKey,
    pub public_key_b64: String,
    pub device_id: String,
}

impl DeviceIdentity {
    pub fn load_or_create() -> Result<Self, ErrorView> {
        let secret = if let Some(encoded) = credentials::get(KEY_ACCOUNT) {
            let raw = STANDARD
                .decode(encoded)
                .map_err(|err| ErrorView::new("device_key_invalid", err.to_string()))?;
            SecretKey::from_slice(&raw)
                .map_err(|_| ErrorView::new("device_key_invalid", "设备密钥格式无效"))?
        } else {
            let secret = SecretKey::random(&mut OsRng);
            credentials::set(KEY_ACCOUNT, &STANDARD.encode(secret.to_bytes()))?;
            secret
        };
        let public = secret.public_key().to_encoded_point(false);
        let public_key_b64 = STANDARD.encode(public.as_bytes());
        let device_id = device_id_for(public.as_bytes());
        Ok(Self {
            secret,
            public_key_b64,
            device_id,
        })
    }

    pub fn sign(&self, message: &str) -> Result<String, ErrorView> {
        let digest = Sha256::digest(message.as_bytes());
        let signing_key = SigningKey::from(&self.secret);
        let signature: Signature = signing_key
            .sign_prehash(&digest)
            .map_err(|_| ErrorView::new("signing_failed", "设备请求签名失败"))?;
        Ok(STANDARD.encode(signature.to_der().as_bytes()))
    }
}

fn device_id_for(public_key: &[u8]) -> String {
    let digest = Sha256::digest(public_key);
    format!("lnx-{}", hex::encode(&digest[..16]))
}

#[cfg(test)]
mod tests {
    use super::*;
    use p256::ecdsa::VerifyingKey;
    use p256::ecdsa::signature::hazmat::PrehashVerifier;

    #[test]
    fn device_id_uses_lnx_prefix() {
        let id = device_id_for(&[0x04; 65]);
        assert!(id.starts_with("lnx-"));
        assert_eq!(id.len(), 4 + 32);
    }

    #[test]
    fn signs_message_with_der_ecdsa() {
        let secret = SecretKey::from_slice(&[7u8; 32]).unwrap();
        let public = secret.public_key().to_encoded_point(false);
        let identity = DeviceIdentity {
            secret: secret.clone(),
            public_key_b64: STANDARD.encode(public.as_bytes()),
            device_id: device_id_for(public.as_bytes()),
        };
        let message = "GET\n/api/profile\n47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU\n2026-11-30T00:00:00Z\nbm9uY2U";
        let encoded = identity.sign(message).unwrap();
        let signature = Signature::from_der(&STANDARD.decode(encoded).unwrap()).unwrap();
        let verifying = VerifyingKey::from(secret.public_key());
        verifying
            .verify_prehash(&Sha256::digest(message.as_bytes()), &signature)
            .expect("signature verifies");
    }
}
