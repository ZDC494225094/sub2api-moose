// Import only the marks displayed on the orbit, without the React icon components.
import openai from '@lobehub/icons-static-svg/icons/openai.svg'
import anthropic from '@lobehub/icons-static-svg/icons/anthropic.svg'
import gemini from '@lobehub/icons-static-svg/icons/gemini-color.svg'
import deepseek from '@lobehub/icons-static-svg/icons/deepseek-color.svg'
import qwen from '@lobehub/icons-static-svg/icons/qwen-color.svg'
import meta from '@lobehub/icons-static-svg/icons/meta-color.svg'
import claude from '@lobehub/icons-static-svg/icons/claude-color.svg'
import grok from '@lobehub/icons-static-svg/icons/grok.svg'
import mistral from '@lobehub/icons-static-svg/icons/mistral-color.svg'
import kimi from '@lobehub/icons-static-svg/icons/kimi-color.svg'
import zhipu from '@lobehub/icons-static-svg/icons/zhipu-color.svg'
import doubao from '@lobehub/icons-static-svg/icons/doubao-color.svg'
import hunyuan from '@lobehub/icons-static-svg/icons/hunyuan-color.svg'
import minimax from '@lobehub/icons-static-svg/icons/minimax-color.svg'
import cohere from '@lobehub/icons-static-svg/icons/cohere-color.svg'
import perplexity from '@lobehub/icons-static-svg/icons/perplexity-color.svg'
import nvidia from '@lobehub/icons-static-svg/icons/nvidia-color.svg'
import stepfun from '@lobehub/icons-static-svg/icons/stepfun.svg'
import baichuan from '@lobehub/icons-static-svg/icons/baichuan-color.svg'
import midjourney from '@lobehub/icons-static-svg/icons/midjourney.svg'
import flux from '@lobehub/icons-static-svg/icons/flux.svg'
import kling from '@lobehub/icons-static-svg/icons/kling-color.svg'
import hailuo from '@lobehub/icons-static-svg/icons/hailuo-color.svg'
import jimeng from '@lobehub/icons-static-svg/icons/jimeng-color.svg'
import suno from '@lobehub/icons-static-svg/icons/suno.svg'
import openrouter from '@lobehub/icons-static-svg/icons/openrouter-color.svg'
import ollama from '@lobehub/icons-static-svg/icons/ollama.svg'
import groq from '@lobehub/icons-static-svg/icons/groq.svg'
import together from '@lobehub/icons-static-svg/icons/together-color.svg'
import fireworks from '@lobehub/icons-static-svg/icons/fireworks-color.svg'
import runway from '@lobehub/icons-static-svg/icons/runway.svg'

export const orbitLogos = [
  { name: 'OpenAI', src: openai, invertOn: 'dark' },
  { name: 'Anthropic', src: anthropic, invertOn: 'dark' },
  { name: 'Gemini', src: gemini },
  { name: 'DeepSeek', src: deepseek },
  { name: 'Qwen', src: qwen },
  { name: 'Meta', src: meta },
  { name: 'Claude', src: claude },
  { name: 'Grok', src: grok, invertOn: 'dark' },
  { name: 'Mistral', src: mistral },
  { name: 'Kimi', src: kimi, invertOn: 'light' },
  { name: 'Zhipu', src: zhipu },
  { name: 'Doubao', src: doubao },
  { name: 'Hunyuan', src: hunyuan },
  { name: 'MiniMax', src: minimax },
  { name: 'Cohere', src: cohere },
  { name: 'Perplexity', src: perplexity },
  { name: 'NVIDIA', src: nvidia },
  { name: 'StepFun', src: stepfun, invertOn: 'dark' },
  { name: 'Baichuan', src: baichuan },
  { name: 'Midjourney', src: midjourney, invertOn: 'dark' },
  { name: 'FLUX', src: flux, invertOn: 'dark' },
  { name: 'Kling', src: kling },
  { name: 'Hailuo', src: hailuo },
  { name: 'Jimeng', src: jimeng },
  { name: 'Suno', src: suno, invertOn: 'dark' },
  { name: 'OpenRouter', src: openrouter },
  { name: 'Ollama', src: ollama, invertOn: 'dark' },
  { name: 'Groq', src: groq, invertOn: 'dark' },
  { name: 'Together AI', src: together },
  { name: 'Fireworks', src: fireworks },
  { name: 'Runway', src: runway, invertOn: 'dark' },
] satisfies { name: string; src: string; invertOn?: 'light' | 'dark' }[]
