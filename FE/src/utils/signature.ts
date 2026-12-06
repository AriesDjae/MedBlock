import type { Signer } from 'ethers';

export async function signMessage(
  signer: Signer,
  message: string
): Promise<string> {
  return signer.signMessage(message);
}
