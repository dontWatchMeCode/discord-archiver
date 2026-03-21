import axios from 'axios'

axios.defaults.timeout = 30000

const apiClient = axios.create({
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
})

apiClient.interceptors.response.use(
  (response) => response,
  (error) => {
    return Promise.reject(error)
  }
)

export { apiClient }

export function configureApiDefaults(options?: { timeout?: number }) {
  if (options?.timeout !== undefined) {
    axios.defaults.timeout = options.timeout
    apiClient.defaults.timeout = options.timeout
  }
}
