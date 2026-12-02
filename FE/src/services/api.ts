import axios from "axios";
import { JsonRpcSigner } from "ethers";
import { MedicalRecordPayload } from "../types/medical";

const API_URL = "http://localhost:8080/api";
const TOKEN_STORAGE_KEY = "token";

export function getAuthToken(): string | null {
  return localStorage.getItem(TOKEN_STORAGE_KEY);
}

export function setAuthToken(token: string): void {
  localStorage.setItem(TOKEN_STORAGE_KEY, token);
}

export function clearAuthToken(): void {
  localStorage.removeItem(TOKEN_STORAGE_KEY);
}

function isTokenValid(token: string): boolean {
  try {
    const parts = token.split(".");
    if (parts.length !== 3) return false;
    const base64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    const payload = JSON.parse(atob(base64));
    if (typeof payload.exp !== "number") return false;
    return payload.exp * 1000 > Date.now() + 5000;
  } catch {
    return false;
  }
}

async function getBearerHeaders(signer?: JsonRpcSigner): Promise<Record<string, string>> {
  let token = getAuthToken();
  if (!token || !isTokenValid(token)) {
    if (!signer) {
      clearAuthToken();
      throw new Error("Session expired or missing. Please login again.");
    }
    const loginRes = await loginUser(signer);
    token = loginRes?.token ?? getAuthToken();
  }
  if (!token) {
    throw new Error("Authentication token unavailable. Please login.");
  }
  return {
    Authorization: `Bearer ${token}`,
  };
}

export async function createMedicalRecord(
  payload: MedicalRecordPayload,
  signer?: JsonRpcSigner
) {
  const headers = await getBearerHeaders(signer);
  const { patient_address, diagnosis, treatment } = payload;

  const res = await axios.post(
    `${API_URL}/medical-record`,
    { patient_address, diagnosis, treatment },
    { headers }
  );

  return res.data;
}

export async function getMedicalRecords(signer?: JsonRpcSigner) {
  const headers = await getBearerHeaders(signer);

  const res = await axios.get(`${API_URL}/medical-record`, { headers });

  return res.data;
}

export async function getServices() {
  const res = await axios.get(`${API_URL.replace("/api", "")}/api/services`);
  return res.data;
}

export async function registerUser(signer: JsonRpcSigner, name?: string) {
  const address = await signer.getAddress();
  const message = `Medblock Register: ${address} at ${new Date().toISOString()}`;
  const signature = await signer.signMessage(message);

  const res = await axios.post(
    `${API_URL.replace("/api", "")}/api/register`,
    { name },
    {
      headers: {
        "X-Message": message,
        "X-Signature": signature,
      },
    }
  );

  return res.data;
}

export async function requestNonce(wallet: string) {
  const res = await axios.post(`${API_URL.replace("/api", "")}/api/nonce`, {
    wallet,
  });
  return res.data;
}

export async function loginUser(signer: JsonRpcSigner) {
  const address = await signer.getAddress();
  const { nonce } = await requestNonce(address);
  const signature = await signer.signMessage(nonce);

  const res = await axios.post(
    `${API_URL.replace("/api", "")}/api/login`,
    {},
    {
      headers: {
        "X-Message": nonce,
        "X-Signature": signature,
      },
    }
  );

  if (res.data?.token) {
    setAuthToken(res.data.token);
  }

  return res.data;
}

/**
 * Upload file to IPFS via backend Pinata using JWT Bearer authentication.
 *
 * @param file - File to upload
 * @param signer - Optional Ethers signer to refresh JWT session via nonce login if needed
 * @returns Object dengan ipfsHash
 */
export async function uploadFileToIPFS(
  file: File,
  signer?: JsonRpcSigner
): Promise<{ ipfsHash: string }> {
  const headers = await getBearerHeaders(signer);

  const formData = new FormData();
  formData.append("file", file);

  const res = await axios.post(`${API_URL}/ipfs/upload`, formData, {
    headers,
    maxContentLength: Infinity,
    maxBodyLength: Infinity,
  });

  return res.data;
}
